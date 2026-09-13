function showConfirm(message, anchorEl) {
  return new Promise(function (resolve) {
    var existing = document.querySelector('.confirm-popover');
    if (existing) { existing.remove(); resolve(false); return; }

    var pop = document.createElement('div');
    pop.className = 'tw:z-[1050]';
    pop.innerHTML =
      '<div class="tw:absolute tw:-bottom-1 tw:left-1/2 tw:-translate-x-1/2 tw:w-2 tw:h-2 tw:bg-white tw:border-r tw:border-b tw:border-gray-300 tw:rotate-45"></div>' +
      '<div class="tw:bg-white tw:border tw:border-gray-300 tw:rounded-md tw:px-3 tw:py-2 tw:shadow-md tw:flex tw:items-center tw:gap-2.5 tw:whitespace-nowrap">' +
        '<span class="tw:text-xs tw:text-gray-700">' + message + '</span>' +
        '<div class="tw:flex tw:gap-1">' +
          '<button type="button" style="font-size: 12px;" class="tw:border-0 tw:rounded tw:px-2 tw:py-0.5 tw:text-sm tw:leading-3.5 tw:cursor-pointer tw:bg-zinc-400 tw:text-white tw:border-zinc-400 tw:transition-colors" data-action="cancel">取消</button>' +
          '<button type="button" style="font-size: 12px;" class="tw:border-0 tw:rounded tw:px-2 tw:py-0.5 tw:text-sm tw:leading-3.5 tw:cursor-pointer tw:bg-emerald-500 tw:text-white hover:tw:bg-emerald-600 tw:transition-colors" data-action="ok">确定</button>' +
        '</div>' +
      '</div>';

    document.body.appendChild(pop);

    var rect = anchorEl.getBoundingClientRect();
    pop.style.position = 'absolute';
    pop.style.left = (rect.left + rect.width / 2 - pop.offsetWidth / 2 + window.scrollX) + 'px';
    pop.style.top = (rect.top - pop.offsetHeight - 8 + window.scrollY) + 'px';

    function cleanup(result) {
      pop.remove();
      document.removeEventListener('mousedown', outsideClick);
      resolve(result);
    }

    pop.querySelector('[data-action="ok"]').addEventListener('click', function () { cleanup(true); });
    pop.querySelector('[data-action="cancel"]').addEventListener('click', function () { cleanup(false); });

    function outsideClick(e) {
      if (!pop.contains(e.target) && e.target !== anchorEl) cleanup(false);
    }

    setTimeout(function () { document.addEventListener('mousedown', outsideClick); }, 0);
  });
}

const add_listener_validation = new JustValidateManager("#add_listener_form", {
    errorFieldCssClass: "is-invalid",
    errorLabelCssClass: "text-danger",
    focusInvalidField: true,
    lockForm: true,
});

// Envoy 运行时监听端口占用检查结果缓存（驱动 JustValidate 的自定义规则）
window.__listenerPortCheck = {
  port: null,
  checked: false,
  inUse: false,
  listenerNames: [],
  hostProcessInfos: [],
};

let __listenerPortCheckSeq = 0;
let __listenerPortCheckTenantID = null;

function getListenerTenantID() {
  if (__listenerPortCheckTenantID) return __listenerPortCheckTenantID;
  const form = document.getElementById("add_listener_form");
  const action = form ? form.getAttribute("action") : "";
  const parts = (action || "").split("/").filter(Boolean);
  __listenerPortCheckTenantID = parts.length ? parts[parts.length - 1] : "";
  return __listenerPortCheckTenantID;
}

function setListenerPortCheckState(port, checked, inUse, listenerNames, hostProcessInfos) {
  window.__listenerPortCheck = {
    port: port,
    checked: !!checked,
    inUse: !!inUse,
    listenerNames: listenerNames || [],
    hostProcessInfos: hostProcessInfos || [],
  };
}

async function fetchListenerPortUsage(port, excludeListenerName) {
  const tenantID = getListenerTenantID();
  if (!tenantID) {
    return { inUse: false, listenerNames: [], hostProcessInfos: [] };
  }

  const res = await axios({
    method: "GET",
    url: "/api/listeners/port-used/" + tenantID,
    params: {
      port: port,
      excludeListenerName: excludeListenerName || "",
    },
  });

  if (res.data.code != 200) {
    throw new Error(res.data.msg || "port check failed");
  }

  return res.data.data || { inUse: false, listenerNames: [], hostProcessInfos: [] };
}

add_listener_validation.addField("#listener_name", [
  {
    rule: 'required',
    errorMessage: '* Listener Name 不能为空',
  },
  {
    rule: 'minLength',
    value: 5,
    errorMessage: '* Listener Name 至少需要5个字符',
  },
  {
    rule: 'maxLength',
    value: 35,
    errorMessage: '* Listener Name 不能超过35个字符',
  },
  {
    rule: 'customRegexp',
    value: /^[a-zA-Z0-9_-]+$/,
    errorMessage: '* 只能包含字母、数字、下划线和中划线',
  },
], { errorsContainer: "#listener_name_validate_container" });

add_listener_validation.addField("#listener_port", [
  {
    rule: 'required',
    errorMessage: '* 端口不能为空',
  },
  {
    rule: 'minLength',
    value: 2,
    errorMessage: '* 端口至少需要2个字符',
  },
  {
    rule: 'maxLength',
    value: 5,
    errorMessage: '* IP Address 不能超过5个字符',
  },
  {
    rule: 'customRegexp',
    value: /^[0-9]+$/,
    errorMessage: '* 请输入有效的端口（如：80、9200 或 8080）',
  },
  {
    rule: "portInUseByEnvoy",
    validator: function (value) {
      const port = parseInt(value);
      if (!Number.isFinite(port)) return true;

      const check = window.__listenerPortCheck;
      if (!check) return true;
      if (check.port !== port) return true; // 还没检查到当前输入值
      if (!check.checked) return true; // 检查进行中/失败时不阻塞

      return !check.inUse;
    },
    errorMessage: function (value) {
      const port = parseInt(value);
      const check = window.__listenerPortCheck;
      if (!check || check.port !== port || !check.checked || !check.inUse) return "";

      if (check.listenerNames && check.listenerNames.length) {
        return '* 端口已被占用（监听器：' + check.listenerNames.join(",") + '）';
      }

      if (check.hostProcessInfos && check.hostProcessInfos.length) {
        var procs = check.hostProcessInfos.map(function (p) {
          if (p && p.name && p.pid !== undefined) {
            return p.name + ' (PID ' + p.pid + ')';
          }
          if (p && p.pid !== undefined) {
            return 'PID ' + p.pid;
          }
          return '';
        }).filter(Boolean);
        return '* 端口已被占用（进程：' + procs.join(",") + '）';
      }

      return '* 端口已被占用';
    }
  }
], { errorsContainer: "#listener_port_validate_container" });

add_listener_validation.addField("#route_name", [
  {
    rule: 'required',
    errorMessage: '* 路由名称不能为空',
  },
  {
    rule: 'minLength',
    value: 5,
    errorMessage: '* 路由名称至少需要5个字符',
  },
  {
    rule: 'maxLength',
    value: 35,
    errorMessage: '* 路由名称不能超过35个字符',
  },
  {
    rule: 'customRegexp',
    value: /^[a-zA-Z0-9_-]+$/,
    errorMessage: '* 只能包含字母、数字、下划线和中划线',
  },
], { errorsContainer: "#route_name_validate_container" });

add_listener_validation.addField("#stream_idle_timeout", [
  {
    rule: 'required',
    errorMessage: '* Stream Idle Timeout 不能为空',
  },
  {
    rule: 'customRegexp',
    value: /^\d+$/,
    errorMessage: '* 必须是非负整数（0 = 使用默认值 300s）',
  },
], { errorsContainer: "#stream_idle_timeout_validate_container" });

add_listener_validation.addField("#idle_timeout", [
  {
    rule: 'required',
    errorMessage: '* Idle Timeout 不能为空',
  },
  {
    rule: 'customRegexp',
    value: /^\d+$/,
    errorMessage: '* 必须是非负整数（0 = 使用默认值 300s）',
  },
], { errorsContainer: "#idle_timeout_validate_container" });

add_listener_validation.addField("#max_concurrent_streams", [
  {
    rule: 'required',
    errorMessage: '* Max Concurrent Streams 不能为空',
  },
  {
    rule: 'customRegexp',
    value: /^\d+$/,
    errorMessage: '* 必须是非负整数（0 = 使用默认值 1000）',
  },
], { errorsContainer: "#max_concurrent_streams_validate_container" });

add_listener_validation.addField("#per_connection_buffer_limit_bytes", [
  {
    rule: 'required',
    errorMessage: '* Per-Connection Buffer 不能为空',
  },
  {
    rule: 'customRegexp',
    value: /^\d+$/,
    errorMessage: '* 必须是非负整数（0 = 使用默认值 4MB）',
  },
], { errorsContainer: "#per_connection_buffer_limit_bytes_validate_container" });

var rlsBucketFields = [
  ["#rls_global_rate_per_sec", "Global RatePerSec"],
  ["#rls_global_burst", "Global Burst"],
  ["#rls_user_rate_per_sec", "User RatePerSec"],
  ["#rls_user_burst", "User Burst"]
];

var rlsWindowFields = [
  ["#rls_global_limit", "Global Limit"],
  ["#rls_global_window_sec", "Global WindowSec"],
  ["#rls_user_limit", "User Limit"],
  ["#rls_user_window_sec", "User WindowSec"]
];

function addRlsPositiveIntField(selector, label) {
  if (add_listener_validation.hasField(selector)) {
    return;
  }

  add_listener_validation.addField(selector, [
    {
      rule: "required",
      errorMessage: "* " + label + " 不能为空",
    },
    {
      rule: "customRegexp",
      value: /^[1-9]\d*$/,
      errorMessage: "* " + label + " 必须是正整数",
    },
  ], { errorsContainer: selector + "_validate_container" });
}

function rlsFilterOn() {
  var el = document.getElementById("filter_rls") ||
    document.querySelector('#add_listener_form input[name="filters"][value="RlsFilter"]');
  return !!(el && el.checked);
}

function clearRlsFieldValidation(item) {
  add_listener_validation.removeField(item[0]);
  var el = document.querySelector(item[0]);
  if (el) el.classList.remove("is-invalid");
  var box = document.querySelector(item[0] + "_validate_container");
  if (box) box.innerHTML = "";
}

function disableRlsInputValidation() {
  rlsBucketFields.forEach(clearRlsFieldValidation);
  rlsWindowFields.forEach(clearRlsFieldValidation);
  var scopeBox = document.getElementById("rls_scope_validate_container");
  if (scopeBox) scopeBox.textContent = "";
  var layersBox = document.getElementById("rls_layers_validate_container");
  if (layersBox) layersBox.textContent = "";
}

function syncRlsValidation(windowAlgo) {
  if (!rlsFilterOn()) {
    disableRlsInputValidation();
    return;
  }

  var on = windowAlgo ? rlsWindowFields : rlsBucketFields;
  var off = windowAlgo ? rlsBucketFields : rlsWindowFields;

  off.forEach(clearRlsFieldValidation);

  on.forEach(function (item) {
    var el = document.querySelector(item[0]);

    if (el && el.disabled) {
      clearRlsFieldValidation(item);
      return;
    }

    addRlsPositiveIntField(item[0], item[1]);
  });
}

function add_tls_crt_file_validation() {
  add_listener_validation.addField(
      "#tls-crt-file",
      [
        {
          rule: "minFilesCount",
          value: 1,
          errorMessage: "* 请选择 TLs 证书文件",
        },
      ],
      {
        errorsContainer: "#tls-crt-file_validate_container",
      },
  );
}

function add_tls_key_file_validation() {
  add_listener_validation.addField(
      "#tls-key-file",
      [
        {
          rule: "minFilesCount",
          value: 1,
          errorMessage: "* 请选择 TLs 证书文件",
        },
      ],
      {
        errorsContainer: "#tls-key-file_validate_container",
      },
  );
}

function getListenerDomains() {
  var seen = {};
  var domains = [];

  Array.from($('#listener_domains_container .domain-tag')).forEach(function (tag) {
    var value = (tag.getAttribute('data-value') || '').trim();
    if (!value || seen[value]) return;
    seen[value] = true;
    domains.push(value);
  });

  return domains;
};

$("#add_listener_form").on('submit', async (event) =>  {
  event.preventDefault();

  if (!rlsFilterOn()) {
    disableRlsInputValidation();
  }

  // 表单验证
  if (!await add_listener_validation.validation.revalidate()) {

      return;
  }

  // 最终接口校验：避免 debounce 未完成/竞态导致绕过
  const submitPort = parseInt($("#listener_port").val());
  const excludeListenerName = readQueryString("listenerName") || "";
  try {
    const usage = await fetchListenerPortUsage(submitPort, excludeListenerName);
    setListenerPortCheckState(
      submitPort,
      true,
      usage.inUse,
      usage.listenerNames || [],
      usage.hostProcessInfos || []
    );

    await add_listener_validation.validation.revalidateField("#listener_port");

    if (usage.inUse) {
      var names = usage.listenerNames || [];
      var procs = usage.hostProcessInfos || [];
      var procText = procs.map(function (p) {
        if (!p) return '';
        if (p.name && p.pid !== undefined) return p.name + ' (PID ' + p.pid + ')';
        if (p.pid !== undefined) return 'PID ' + p.pid;
        return '';
      }).filter(Boolean).join(",");
      showFlashError(names.length
        ? ("端口已被占用（监听器：" + names.join(",") + "）")
        : (procText
          ? ("端口已被占用（进程：" + procText + "）")
          : "端口已被占用"));
      return;
    }
  } catch (e) {
    showFlashError(e && e.message ? e.message : "端口检查失败");
    return;
  }

  const submitter = event.originalEvent.submitter;
  const value = submitter ? submitter.value : null;

  var _action=$(event.currentTarget).attr("action");

  if (value == "update") {
    if (!await showConfirm("确定更新吗？", submitter)) {
      return;
    }

    _action = _action + "?listenerName=" + readQueryString("listenerName");
  }

  const formData = new FormData();

  if (window._getListenerFaviconFile) {
    const faviconFile = window._getListenerFaviconFile();
    if (faviconFile) formData.append("favicon_file", faviconFile);
  }
  formData.append(
    "favicon_remove",
    window._shouldRemoveListenerFavicon && window._shouldRemoveListenerFavicon() ? "true" : "false"
  );

  formData.append("listener_name", $("#listener_name").val());
  formData.append("listener_port", parseInt($("#listener_port").val()));
  formData.append("protocol", $("#protocol").val());
  formData.append("route_name", $("#route_name").val());
  formData.append("domain_names", getListenerDomains().toString());

  if (window._getTlsFiles) {
    var tlsFiles = window._getTlsFiles();

    Object.keys(tlsFiles).forEach(function (domain) {
      var pair = tlsFiles[domain];

      // 已存在于数据库的回显项: 保留, 不重传
      if (pair.cid) return;

      if (pair.crt) formData.append("tls_crt[]", pair.crt);
      if (pair.key) formData.append("tls_key[]", pair.key);
    });
  }

  if (window._getDeletedTlsIds) {
    var deletedIds = window._getDeletedTlsIds();
    if (deletedIds && deletedIds.length) {
      formData.append("tls_deleted_ids", deletedIds.join(","));
    }
  }

  formData.append("network_rbac_allow", $("#network_rbac_allow").val());
  formData.append("http_rbac_allow", $("#http_rbac_allow").val());
  formData.append("http_rbac_block_user_ip", $("#http_rbac_block_user_ip").val());
  formData.append("description", $("#description").val());

  formData.append("stream_idle_timeout", parseInt($("#stream_idle_timeout").val()) || 0);
  formData.append("idle_timeout", parseInt($("#idle_timeout").val()) || 0);
  formData.append("max_concurrent_streams", parseInt($("#max_concurrent_streams").val()) || 0);
  formData.append("per_connection_buffer_limit_bytes", parseInt($("#per_connection_buffer_limit_bytes").val()) || 0);

  if (rlsFilterOn() && (!rlsLayersValid(true) || !rlsScopesValid(true))) {
    return;
  }

  formData.append("rls_algorithm", rlsAlgorithmValue());
  formData.append("rls_enable_l1", rlsLayerOn("rls_enable_l1") ? "true" : "false");
  formData.append("rls_enable_l2", rlsLayerOn("rls_enable_l2") ? "true" : "false");
  formData.append("rls_enable_global", rlsLayerOn("rls_enable_global") ? "true" : "false");
  formData.append("rls_enable_user", rlsLayerOn("rls_enable_user") ? "true" : "false");
  formData.append("rls_global_rate_per_sec", parseInt($("#rls_global_rate_per_sec").val()) || 0);
  formData.append("rls_global_burst", parseInt($("#rls_global_burst").val()) || 0);
  formData.append("rls_global_limit", parseInt($("#rls_global_limit").val()) || 0);
  formData.append("rls_global_window_sec", parseInt($("#rls_global_window_sec").val()) || 0);
  formData.append("rls_user_rate_per_sec", parseInt($("#rls_user_rate_per_sec").val()) || 0);
  formData.append("rls_user_burst", parseInt($("#rls_user_burst").val()) || 0);
  formData.append("rls_user_limit", parseInt($("#rls_user_limit").val()) || 0);
  formData.append("rls_user_window_sec", parseInt($("#rls_user_window_sec").val()) || 0);

  var filterCatalog = [
    "AuthzFilter",
    "RlsFilter",
    "ExtRewriteFilter",
    "ExtProcFilter",
    "CompressorFilter",
    "MaxRequestBytesFilter",
    "LuaRpcFilter",
    "LuaHeaderFilter",
    "LuaTargetClusterFilter",
    "LuaInjectHeaderFilter",
    "AlsSidecar",
    "AlsLogFile",
    "AlsLogStdout",
    "ShadowFilter"
  ];

  var selectedFilters = new Set(Array.from(document.querySelectorAll('#add_listener_form input[name="filters"]:checked')).map(function (el) {
    return el.value;
  }));

  filterCatalog.forEach(function (name) {
    if (selectedFilters.has(name)) {
      formData.append("filters", name);
    }
  });

  debugger

  axios({
    method: "POST",
    url: _action,
    data: formData,
  }).then((res) => {
    if (res.data.code != 200) {
      showFlashError(res.data.msg || "操作失败");

      return;
    }

    window.location.href = getQueryString("listenerName", $("#listener_name").val());
  }).catch((err) => {
    var msg = "请求失败";
    if (err.response && err.response.data && err.response.data.msg) {
      msg = err.response.data.msg;
    } else if (err.message) {
      msg = err.message;
    }
    showFlashError(msg);
  });
});

function rlsAlgorithmValue() {
  var el = document.querySelector("#add_listener_form select#rls_algorithm");
  return (el && el.value) || "token_bucket";
}

function rlsIsWindowAlgo() {
  var algo = rlsAlgorithmValue();
  return algo === "fixed_window" || algo === "sliding_window" ||
    algo === "sliding_window_log" || algo === "concurrency";
}

function setRlsInputsEditable(ids, editable) {
  ids.forEach(function (id) {
    var el = document.getElementById(id);
    if (!el) return;
    el.disabled = !editable;
    el.readOnly = !editable;
    el.classList.toggle("rls-input-locked", !editable);
    el.setAttribute("aria-disabled", editable ? "false" : "true");
  });
}

function syncRlsScopeInputs() {
  setRlsInputsEditable([
    "rls_global_rate_per_sec",
    "rls_global_burst",
    "rls_global_limit",
    "rls_global_window_sec"
  ], rlsLayerOn("rls_enable_global"));
  setRlsInputsEditable([
    "rls_user_rate_per_sec",
    "rls_user_burst",
    "rls_user_limit",
    "rls_user_window_sec"
  ], rlsLayerOn("rls_enable_user"));
  syncRlsValidation(rlsIsWindowAlgo());
}

function rlsLayerOn(id) {
  var el = document.getElementById(id);
  return !!(el && el.checked);
}

function rlsGuideNumber(id, fallback) {
  var el = document.getElementById(id);
  var n = el ? parseInt(el.value, 10) : NaN;
  return n > 0 ? n : fallback;
}

function syncRlsGuide() {
  var body = document.getElementById("rls_config_guide_body");
  var hint = document.getElementById("rls_layers_hint");
  if (!body) return;

  var algo = rlsAlgorithmValue();
  var l1 = rlsLayerOn("rls_enable_l1");
  var l2 = rlsLayerOn("rls_enable_l2");
  var windowAlgo = rlsIsWindowAlgo();
  var n = 8;
  var rate = windowAlgo
    ? rlsGuideNumber("rls_global_limit", 10000)
    : rlsGuideNumber("rls_global_rate_per_sec", 10000);
  var burst = windowAlgo
    ? rate
    : rlsGuideNumber("rls_global_burst", 20000);
  var cluster = rate * n;
  var clusterBurst = burst * n;
  var unit = windowAlgo ? "次/窗" : "/s";
  var rateLabel = windowAlgo ? "Limit" : "RatePerSec";

  if (hint) {
    if (algo === "token_bucket" || algo === "leaky_bucket" || algo === "gcra") {
      hint.textContent = l2
        ? "至少选一层。令牌桶 / 漏桶 / GCRA 开着 L2 也几乎不走 Redis，稳态仍是每台一份 R，可只开 L1。"
        : "至少选一层。当前只开 L1：本机判定，无 Redis 账本。多台合计约 N × " + rateLabel + "。";
    } else {
      hint.textContent = l2
        ? "至少选一层。窗口 / 并发开了 L2 时允许路径回 Redis，多台合计才接近配额。"
        : "至少选一层。窗口 / 并发只开 L1 时仍是每台一份，要集群合计请开 L2。";
    }
  }

  var rows;
  if (windowAlgo) {
    rows =
      "<tr><td>单台上限</td><td>≤ " + rate + " " + unit + "</td></tr>" +
      "<tr><td>8 台只开 L1</td><td>约 <strong>" + cluster + "</strong> " + unit + "</td></tr>" +
      "<tr><td>8 台且开了 L2</td><td>允许回 Redis，合计接近 " + rate + " " + unit + "</td></tr>";
  } else {
    rows =
      "<tr><td>稳态 QPS</td><td>≤ " + rate + unit + "</td><td>约 <strong>" + cluster + unit + "</strong></td></tr>" +
      "<tr><td>瞬时突发</td><td>≤ " + burst + "</td><td>最多约 <strong>" + clusterBurst + "</strong>（各桶都满时）</td></tr>";
  }

  var table = windowAlgo
    ? "<table><thead><tr><th></th><th>按当前 Global " + rateLabel + "=" + rate + "</th></tr></thead><tbody>" + rows + "</tbody></table>"
    : "<table><thead><tr><th></th><th>单台</th><th>8 台</th></tr></thead><tbody>" + rows + "</tbody></table>";

  var extra;
  if (algo === "token_bucket" || algo === "leaky_bucket" || algo === "gcra") {
    extra =
      "<p class=\"tw:m-0 tw:mt-1\">L2 开着也改不了：只有 miss / 过期才 EVAL，命中会续期，空了本地 429。有持续流量时 Redis 不是账本，8 台就是 8 只独立桶。</p>" +
      "<p class=\"tw:m-0 tw:mt-1\">这是本机保护，不是集群总限额。要全局限 " + rate + "/s，得把 Redis 当唯一账本（尚未落地）。<strong>可以不开 L2</strong>，少一次 Redis 依赖。</p>";
  } else {
    extra = l2
      ? "<p class=\"tw:m-0 tw:mt-1\">当前算法开了 L2：允许路径回 Redis，多台合计才接近全局限额。L1 只做拒绝缓存，不在本地把 remaining 花光。</p>"
      : "<p class=\"tw:m-0 tw:mt-1\">当前算法只开 L1：每台各记各的，8 台约 8 × " + rateLabel + "。若要多台合计接近配额，请开 L2。</p>";
  }

  var layerState = (l1 ? "L1 开" : "L1 关") + " · " + (l2 ? "L2 开" : "L2 关");

  body.innerHTML =
    "<p class=\"tw:m-0 tw:mt-1\">" + layerState + "。配置的 " + rateLabel + " 是<strong>每台</strong>的限额，不是集群总限额。例：Global=" + rate + unit + "、部署 8 台。</p>" +
    table +
    extra;
}

function rlsLayersValid(showError) {
  var box = document.getElementById("rls_layers_validate_container");
  var ok = rlsLayerOn("rls_enable_l1") || rlsLayerOn("rls_enable_l2");

  if (box) {
    box.textContent = ok || !showError ? "" : "* 至少选择 L1 或 L2";
  }

  return ok;
}

function guardRlsLayer(el) {
  if (rlsLayerOn("rls_enable_l1") || rlsLayerOn("rls_enable_l2")) {
    rlsLayersValid(false);
    return;
  }

  if (el) {
    el.checked = true;
  }

  rlsLayersValid(true);
  syncRlsGuide();
}

function rlsScopesValid(showError) {
  var box = document.getElementById("rls_scope_validate_container");
  var ok = rlsLayerOn("rls_enable_global") || rlsLayerOn("rls_enable_user");

  if (box) {
    box.textContent = ok || !showError ? "" : "* 至少选择全局限流或用户限流";
  }

  return ok;
}

function guardRlsScope(el) {
  if (rlsLayerOn("rls_enable_global") || rlsLayerOn("rls_enable_user")) {
    rlsScopesValid(false);
    syncRlsScopeInputs();
    return;
  }

  if (el) {
    el.checked = true;
  }

  rlsScopesValid(true);
  syncRlsScopeInputs();
}

function syncRlsAlgorithmSection() {
  var section = document.getElementById("rls_algorithm_section");
  if (!section) return;
  section.style.display = rlsFilterOn() ? "block" : "none";
}

window.syncRlsFields = function (algo) {
  syncRlsAlgorithmSection();
  var sel = document.querySelector("#add_listener_form select#rls_algorithm");

  if (!algo || (sel && !Array.from(sel.options).some(function (o) { return o.value === algo; }))) {
    algo = rlsAlgorithmValue();
  }

  var windowAlgo = algo === "fixed_window" || algo === "sliding_window" ||
    algo === "sliding_window_log" || algo === "concurrency";
  var hold = algo === "concurrency";
  var bucket = document.getElementById("rls_bucket_fields");
  var windowFields = document.getElementById("rls_window_fields");
  var desc = document.getElementById("rls_algorithm_desc");
  var globalScopeLabel = document.getElementById("rls_global_scope_label");
  var userScopeLabel = document.getElementById("rls_user_scope_label");

  if (bucket) bucket.style.display = windowAlgo ? "none" : "";
  if (windowFields) windowFields.style.display = windowAlgo ? "" : "none";
  if (globalScopeLabel) {
    globalScopeLabel.textContent = windowAlgo
      ? (hold ? "Global Limit / HoldSec" : "Global Limit / WindowSec")
      : "Global RatePerSec / Burst";
  }
  if (userScopeLabel) {
    userScopeLabel.textContent = windowAlgo
      ? (hold ? "User Limit / HoldSec" : "User Limit / WindowSec")
      : "User RatePerSec / Burst";
  }

  syncRlsScopeInputs();

  if (desc && sel) {
    var opt = sel.querySelector('option[value="' + algo + '"]') || sel.options[sel.selectedIndex];

    var rows = [
      ["突发", opt && opt.getAttribute("data-burst")],
      ["平滑出流", opt && opt.getAttribute("data-smooth")],
      ["状态量", opt && opt.getAttribute("data-state")],
      ["典型用途", opt && opt.getAttribute("data-use")],
      ["作用", opt && opt.getAttribute("data-role")],
      ["用于哪一层", opt && opt.getAttribute("data-layer")]
    ];

    var title = opt ? (opt.textContent || "").trim() : "";
    desc.className = "cp-text tw:mt-1 tw:grid tw:grid-cols-2 tw:gap-x-4 tw:gap-y-0.5 tw:p-1.5";
    desc.innerHTML =
      "<div class=\"tw:col-span-2\"><span class=\"tw:font-semibold tw:text-gray-900\">" + title + "</span></div>" +
      rows.map(function (row) {
        return "<div><span class=\"tw:font-semibold\">" + row[0] + "：</span>" + (row[1] || "") + "</div>";
      }).join("");
  }

  syncRlsValidation(windowAlgo);
  syncRlsGuide();
};

$(function () {
  const faviconInput = document.getElementById("listener_favicon");
  const faviconDropzone = document.getElementById("listener_favicon_dropzone");

  if (faviconInput && faviconDropzone) {
    const faviconPreview = document.getElementById("listener_favicon_preview");
    const faviconPlaceholder = document.getElementById("listener_favicon_placeholder");
    const faviconFilename = document.getElementById("listener_favicon_filename");
    const faviconStatus = document.getElementById("listener_favicon_status");
    const faviconError = document.getElementById("listener_favicon_error");
    const faviconAction = document.getElementById("listener_favicon_action");
    const faviconActionIcon = document.getElementById("listener_favicon_action_icon");
    const faviconActionText = document.getElementById("listener_favicon_action_text");
    const faviconExistingSrc = faviconPreview.dataset.existingSrc;
    let faviconObjectURL = null;
    let selectedFaviconFile = null;
    let removeStoredFavicon = false;

    function setFaviconSelected(selected) {
      faviconAction.dataset.hasFile = selected ? "true" : "false";
      faviconAction.setAttribute("aria-label", selected ? "移除已选图标" : "选择图标文件");
      faviconActionIcon.className = selected ? "bi bi-x-lg" : "bi bi-upload";
      faviconActionText.textContent = selected ? "移除" : "选择文件";
    }

    function clearFaviconPreview() {
      if (faviconObjectURL) {
        URL.revokeObjectURL(faviconObjectURL);
        faviconObjectURL = null;
      }

      selectedFaviconFile = null;
      faviconPreview.removeAttribute("src");
      faviconPreview.classList.add("tw:hidden");
      faviconPlaceholder.classList.remove("tw:hidden");
      faviconFilename.textContent = removeStoredFavicon ? "当前图标已标记移除" : "尚未选择图标";
      faviconStatus.textContent = removeStoredFavicon
        ? "保存 Listener 后将移除现有图标。"
        : "拖放 PNG、SVG 或 ICO（最大 128 KB）到此处，或点击选择。保存 Listener 时一并上传。";
      setFaviconSelected(false);
    }

    function showExistingFavicon() {
      if (!faviconExistingSrc) {
        clearFaviconPreview();
        return;
      }
      faviconPreview.onload = function () {
        faviconPreview.classList.remove("tw:hidden");
        faviconPlaceholder.classList.add("tw:hidden");
        faviconFilename.textContent = "当前已设置图标";
        faviconStatus.textContent = "已保存的 Listener 图标；选择新文件可替换。";
        setFaviconSelected(true);
      };
      faviconPreview.onerror = function () {
        faviconPreview.classList.add("tw:hidden");
        faviconPlaceholder.classList.remove("tw:hidden");
        faviconFilename.textContent = "已有图标，但无法预览";
        faviconStatus.textContent = "可以选择新文件替换此图标。";
        setFaviconSelected(true);
      };
      faviconPreview.src = faviconExistingSrc;
    }

    function previewFavicon(file) {
      faviconError.textContent = "";
      if (!file) return;

      if (!/\.(png|svg|ico)$/i.test(file.name)) {
        faviconInput.value = "";
        faviconError.textContent = "请选择 PNG、SVG 或 ICO 格式的图标文件。";
        return;
      }
      if (file.size > 128 * 1024) {
        faviconInput.value = "";
        faviconError.textContent = "图标文件不能超过 128 KB。";
        return;
      }

      if (faviconObjectURL) URL.revokeObjectURL(faviconObjectURL);
      faviconObjectURL = URL.createObjectURL(file);
      selectedFaviconFile = file;
      removeStoredFavicon = false;
      const objectURL = faviconObjectURL;
      faviconPreview.onload = function () {
        if (faviconObjectURL !== objectURL) return;
        faviconPreview.classList.remove("tw:hidden");
        faviconPlaceholder.classList.add("tw:hidden");
        faviconFilename.textContent = file.name;
        faviconStatus.textContent = "本地预览已就绪；提交表单后保存并应用。";
        setFaviconSelected(true);
      };
      faviconPreview.onerror = function () {
        if (faviconObjectURL !== objectURL) return;
        clearFaviconPreview();
        faviconInput.value = "";
        faviconError.textContent = "无法预览此文件，请确认它是有效的 PNG、SVG 或 ICO 图标。";
        showExistingFavicon();
      };
      faviconPreview.src = objectURL;
    }

    faviconInput.addEventListener("change", function () {
      previewFavicon(faviconInput.files && faviconInput.files[0]);
    });
    faviconAction.addEventListener("click", function () {
      if (faviconAction.dataset.hasFile === "true") {
        faviconInput.value = "";
        faviconError.textContent = "";
        removeStoredFavicon = !!faviconExistingSrc;
        clearFaviconPreview();
        faviconInput.focus();
      } else {
        faviconInput.click();
      }
    });

    faviconDropzone.addEventListener("dragover", function (event) {
      event.preventDefault();
      faviconDropzone.dataset.dragging = "true";
    });
    faviconDropzone.addEventListener("dragleave", function (event) {
      if (!faviconDropzone.contains(event.relatedTarget)) {
        faviconDropzone.dataset.dragging = "false";
      }
    });
    faviconDropzone.addEventListener("drop", function (event) {
      event.preventDefault();
      faviconDropzone.dataset.dragging = "false";
      previewFavicon(event.dataTransfer.files && event.dataTransfer.files[0]);
    });

    window._getListenerFaviconFile = function () {
      return selectedFaviconFile;
    };
    window._shouldRemoveListenerFavicon = function () {
      return removeStoredFavicon;
    };
    showExistingFavicon();
  }

  window.syncRlsFields();
  var rlsFilterEl = document.getElementById("filter_rls") ||
    document.querySelector('#add_listener_form input[name="filters"][value="RlsFilter"]');
  if (rlsFilterEl) {
    rlsFilterEl.addEventListener("change", function () {
      window.syncRlsFields();
    });
  }
  ["rls_enable_l1", "rls_enable_l2"].forEach(function (id) {
    var el = document.getElementById(id);
    if (!el) return;
    el.addEventListener("change", function () {
      guardRlsLayer(el);
      syncRlsGuide();
    });
  });
  [
    "rls_global_rate_per_sec",
    "rls_global_burst",
    "rls_global_limit",
    "rls_user_rate_per_sec",
    "rls_user_burst",
    "rls_user_limit"
  ].forEach(function (id) {
    var el = document.getElementById(id);
    if (!el) return;
    el.addEventListener("input", syncRlsGuide);
  });
  ["rls_enable_global", "rls_enable_user"].forEach(function (id) {
    var el = document.getElementById(id);
    if (!el) return;
    el.addEventListener("change", function () {
      guardRlsScope(el);
    });
  });

  $("#listener_name").on("blur", function () {
    const url = new URL(window.location.href);

    if (readQueryString("listenerName") != "") {
      if (readQueryString("listenerName") != $(this).val()) {
        // 显示新建按钮
        $('button[type="submit"][value="create"]').show();
      } else {
        // 隐藏新建按钮
        $('button[type="submit"][value="create"]').hide();
      }
    }
  });

  // listener_port 实时（debounce）校验：根据 Envoy 当前实际 listeners 是否已占用端口
  const portEl = document.getElementById("listener_port");

  if (portEl) {
    const debounceMs = 300;
    let timer = null;

    const okIconEl = document.getElementById("listener_port_ok_icon");
    let __listenerPortInteracted = false;

    function hideOkIcon() {
      if (okIconEl) okIconEl.classList.add("tw:hidden");
    }

    function showOkIcon() {
      if (okIconEl) okIconEl.classList.remove("tw:hidden");
    }

    portEl.addEventListener("blur", function () {
      hideOkIcon();
    });

    function normalizePort(v) {
      const s = (v || "").trim();
      if (!/^[0-9]+$/.test(s)) return null;
      const p = parseInt(s);
      if (!Number.isFinite(p) || p <= 0) return null;
      return p;
    }

    portEl.addEventListener("input", function () {
      const port = normalizePort(portEl.value);
      const exclude = readQueryString("listenerName") || "";

      __listenerPortInteracted = true;
      hideOkIcon();

      // 输入不合法时不参与占用校验（由 JustValidate 的 required/customRegexp 兜底）
      if (port === null) {
        setListenerPortCheckState(null, false, false, [], []);
        add_listener_validation.validation.revalidateField("#listener_port");

        return;
      }

      // 清空旧结果，先不阻塞，等待 debounce 后端返回
      setListenerPortCheckState(port, false, false, [], []);
      add_listener_validation.validation.revalidateField("#listener_port");

      clearTimeout(timer);

      timer = setTimeout(async function () {
        const seq = ++__listenerPortCheckSeq;

        try {
          const usage = await fetchListenerPortUsage(port, exclude);
          // 丢弃旧请求返回
          if (seq !== __listenerPortCheckSeq) return;

          setListenerPortCheckState(
            port,
            true,
            usage.inUse,
            usage.listenerNames || [],
            usage.hostProcessInfos || []
          );
          await add_listener_validation.validation.revalidateField("#listener_port");

          if (!usage.inUse && __listenerPortInteracted && document.activeElement === portEl) {
            showOkIcon();
          } else {
            hideOkIcon();
          }
        } catch (e) {
          if (seq !== __listenerPortCheckSeq) return;
          setListenerPortCheckState(port, false, false, [], []);
          await add_listener_validation.validation.revalidateField("#listener_port");

          hideOkIcon();
        }
      }, debounceMs);
    });
  }
})
