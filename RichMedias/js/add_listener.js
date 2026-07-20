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
  return Array.from($('.domain-tag')).map(function (tag) {
    return tag.getAttribute('data-value');
  });
};

$("#add_listener_form").on('submit', async (event) =>  {
  event.preventDefault();

  // 表单验证
  if (!await add_listener_validation.validation.revalidate()) {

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

$(function () {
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
})
