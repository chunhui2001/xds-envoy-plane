package service

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/gsql"
	"xds-envoy-plane/records"
)

const nodeHubDbName = "nodehub_db"

func QueryUserByApiKey(apiKey string, network string) (*entities.UserInfo, error) {
	if _, after, found := strings.Cut(strings.ToLower(apiKey), "bearer "); found {
		apiKey = after
	}

	row, err := gsql.SelectRow[records.APIKeyRecord](
		nodeHubDbName,
		"apikey_select.txt",
		gin.H{
			"api_key": apiKey,
			"network": network,
		},
	)

	if err != nil {
		return nil, err
	}

	if row == nil {
		return nil, nil
	}

	return &entities.UserInfo{
		UserID:   fmt.Sprintf("%d", row.UserID),
		ApiKEY:   row.KeyValue,
		Network:  network,
		UserRole: "r_normal_user",
	}, nil
}
