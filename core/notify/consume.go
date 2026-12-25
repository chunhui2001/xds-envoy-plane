package notify

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"xds-envoy-plane/core"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/redix"
)

const ConsumeEnv = "XDS_NOTIFY_CONSUME"

type Deps struct {
	ListTenants func() []TenantRev
	GetRevision func(tenantID string) uint64
}

type Consumer struct {
	ads  core.ADSServer
	deps Deps

	mu      sync.Mutex
	applied map[string]uint64
}

func Start(ctx context.Context, ads core.ADSServer, deps Deps) *Consumer {
	c := &Consumer{
		ads:     ads,
		deps:    deps,
		applied: make(map[string]uint64),
	}

	redix.Ensure()
	if redix.Client == nil {
		logx.Infof("notify consumer skip: redis disabled")
		c.bootstrap()
		go c.reconcileLoop(ctx)

		return c
	}

	if consumeEnabled() {
		go c.loop(ctx)
	} else {
		logx.Infof("notify consumer skip: %s disabled", ConsumeEnv)
	}

	c.bootstrap()
	go c.reconcileLoop(ctx)

	return c
}

func consumeEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(ConsumeEnv))) {
	case "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

func (c *Consumer) bootstrap() {
	if c.deps.ListTenants == nil {
		return
	}

	for _, t := range c.deps.ListTenants() {
		if t.TenantID == "" {
			continue
		}

		logx.Infof("notify bootstrap tenant=%s revision=%d", t.TenantID, t.Revision)
		c.push(t.TenantID)
		c.mark(t.TenantID, t.Revision)
	}
}

func (c *Consumer) loop(ctx context.Context) {
	logx.Infof("notify consumer: stream=%s", StreamName)
	lastID := "$"

	for {
		if ctx.Err() != nil {
			return
		}

		streams, err := redix.Client.XRead(ctx, &redis.XReadArgs{
			Streams: []string{StreamName, lastID},
			Block:   5 * time.Second,
			Count:   32,
		}).Result()
		if err != nil {
			if errors.Is(err, redis.Nil) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				continue
			}

			logx.Errorf("notify xread: %v", err)
			time.Sleep(time.Second)

			continue
		}

		for _, s := range streams {
			for _, msg := range s.Messages {
				lastID = msg.ID
				c.Apply(EventFromValues(msg.Values))
			}
		}
	}
}

func (c *Consumer) Apply(ev Event) {
	if ev.TenantID == "" {
		logx.Infof("notify skip missing tenant revision=%d origin=%s", ev.Revision, ev.Origin)

		return
	}

	c.mu.Lock()
	current := c.applied[ev.TenantID]
	c.mu.Unlock()

	if ev.Revision == 0 || ev.Revision <= current {
		logx.Infof("notify skip tenant=%s revision=%d origin=%s applied=%d", ev.TenantID, ev.Revision, ev.Origin, current)

		return
	}

	logx.Infof("notify apply tenant=%s revision=%d origin=%s", ev.TenantID, ev.Revision, ev.Origin)
	c.push(ev.TenantID)

	live := ev.Revision
	if c.deps.GetRevision != nil {
		if got := c.deps.GetRevision(ev.TenantID); got > 0 {
			live = got
		}
	}

	// 连续写入时，本条 ReBuild 可能读到旧库，而 GetRevision 已是更新值；
	// 若直接 mark 高版本，后续 notify 会被 skip，Envoy 永远拿不到那次变更。
	if live > ev.Revision {
		logx.Infof("notify catch-up tenant=%s event=%d mysql=%d origin=%s", ev.TenantID, ev.Revision, live, ev.Origin)
		c.push(ev.TenantID)
		if c.deps.GetRevision != nil {
			if got := c.deps.GetRevision(ev.TenantID); got > 0 {
				live = got
			}
		}
	}

	c.mark(ev.TenantID, live)
}

func (c *Consumer) mark(tenantID string, rev uint64) {
	if tenantID == "" || rev == 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if rev > c.applied[tenantID] {
		c.applied[tenantID] = rev
	}
}

func (c *Consumer) Applied(tenantID string) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.applied[tenantID]
}

func (c *Consumer) push(tenantID string) {
	if c.ads == nil {
		return
	}

	if err := c.ads.PushSnapshot(tenantID); err != nil {
		logx.Errorf("notify apply: tenant=%s: %v", tenantID, err)
	}
}

func (c *Consumer) reconcileLoop(ctx context.Context) {
	interval := conf.DefaultReconcileInterval
	if conf.Conf != nil {
		interval = conf.Conf.Server.EffectiveReconcileInterval()
	}
	if interval <= 0 {
		logx.Infof("notify reconcile skip: interval disabled")

		return
	}

	logx.Infof("notify reconcile: interval=%s", interval)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.Reconcile()
		}
	}
}

// Reconcile 读 MySQL 当前 revision，落后则 PushSnapshot。不写库。
func (c *Consumer) Reconcile() {
	if c.deps.ListTenants == nil {
		return
	}

	for _, t := range c.deps.ListTenants() {
		if t.TenantID == "" {
			continue
		}

		from := c.Applied(t.TenantID)
		if t.Revision <= from {
			logx.Debugf("notify reconcile skip tenant=%s from=%d to=%d", t.TenantID, from, t.Revision)

			continue
		}

		logx.Infof("notify reconcile tenant=%s from=%d to=%d", t.TenantID, from, t.Revision)
		c.push(t.TenantID)
		c.mark(t.TenantID, t.Revision)
	}
}
