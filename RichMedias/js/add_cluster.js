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

// 使用示例
const add_cluster_validation = new JustValidateManager("#add_cluster_form", {
    errorFieldCssClass: "is-invalid",
    errorLabelCssClass: "text-danger",
    focusInvalidField: true,
    lockForm: true,
});

// 添加字段
add_cluster_validation.addField("#cluster_name", [
  {
    rule: 'required',
    errorMessage: '* 集群名称不能为空',
  },
  {
    rule: 'minLength',
    value: 5,
    errorMessage: '* 集群名称至少需要5个字符',
  },
  {
    rule: 'maxLength',
    value: 65,
    errorMessage: '* 集群名称不能超过65个字符',
  },
  {
    rule: 'customRegexp',
    value: /^[a-zA-Z0-9_-]+$/,
    errorMessage: '* 只能包含字母、数字、下划线和中划线',
    // value: /^[a-zA-Z0-9\u4e00-\u9fa5_-]+$/,
    // errorMessage: '* 只能包含字母、数字、中文、下划线和中划线',
  },
], { errorsContainer: "#cluster_name_validate_container" });

add_cluster_validation.addField("#service_name", [
  {
    rule: 'required',
    errorMessage: '* 服务名称不能为空',
  },
  {
    rule: 'minLength',
    value: 5,
    errorMessage: '* 服务名称至少需要5个字符',
  },
  {
    rule: 'maxLength',
    value: 65,
    errorMessage: '* 服务名称不能超过65个字符',
  },
  {
    rule: 'customRegexp',
    value: /^[a-zA-Z0-9_-]+$/,
    errorMessage: '* 只能包含字母、数字、下划线和中划线',
  },
], { errorsContainer: "#service_name_validate_container" });

add_cluster_validation.addField("#host_write_literal", [
  {
    rule: 'minLength',
    value: 2,
    errorMessage: '* 服务名称至少需要2个字符',
  },
  {
    rule: 'maxLength',
    value: 64,
    errorMessage: '* 服务名称不能超过64个字符',
  },
  {
    rule: 'customRegexp',
    value: /^(?:(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}|[a-zA-Z0-9_-][a-zA-Z0-9_.-]*|(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?))$/,
    errorMessage: '* 请输入有效的域名或IP地址（如：example.com 或 192.168.1.1）',
  },
], { errorsContainer: "#host_write_literal_validate_container" });

add_cluster_validation.addField("#health_check_uri", [
  {
    rule: 'minLength',
    value: 5,
    errorMessage: '* 端口至少需要5个字符',
  },
  {
    rule: 'maxLength',
    value: 50,
    errorMessage: '* IP Address 不能超过50个字符',
  },
  {
    rule: 'customRegexp',
    value: new RegExp('^[a-zA-Z0-9_/-]+$'),
    errorMessage: '* 请输入有效的路径（如：/info）',
  },
], { errorsContainer: "#health_check_uri_validate_container" });

add_cluster_validation.addField("#description", [
  {
    rule: 'maxLength',
    value: 300,
    errorMessage: '* 不能超过300个字符',
  },
], { errorsContainer: "#description_validate_container" });

add_ip_address_validation(0);
add_port_value_validation(0);

function add_port_value_validation(index) {
  add_cluster_validation.addField("#port_value-" + index, [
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
      errorMessage: '* 请输入有效的端口（如：80 或 8080）',
    },
  ], { errorsContainer: "#port_value-" + index + "_validate_container" });
}

function add_ip_address_validation(index) {
  add_cluster_validation.addField("#ip_address-" + index, [
    {
      rule: 'required',
      errorMessage: '* IP Address 不能为空',
    },
    {
      rule: 'minLength',
      value: 5,
      errorMessage: '* IP Address 至少需要5个字符',
    },
    {
      rule: 'maxLength',
      value: 50,
      errorMessage: '* IP Address 不能超过50个字符',
    },
    {
      rule: 'customRegexp',
      value: /^(?:(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}|[a-zA-Z0-9_-][a-zA-Z0-9_.-]*|(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?))$/,
      errorMessage: '* 请输入有效的域名或IP地址（如：example.com 或 192.168.1.1）',
    },
  ], { errorsContainer: "#ip_address-" + index + "_validate_container" });
}

$("#add_cluster_form").on('submit', async (event) =>  {
  event.preventDefault();

  // 表单验证
  if (!await add_cluster_validation.validation.revalidate()) {
      return;
  }

  const submitter = event.originalEvent.submitter;
  const value = submitter ? submitter.value : null;

  var _action=$(event.currentTarget).attr("action");

  if (value == "update") {
    if (!await showConfirm("确定更新吗？", submitter)) {
      return;
    }

    _action = _action + "?clusterName=" + readQueryString("clusterName");
  }

  var ipConfigs = []

  $(".ip-config").each((index, element) => {
      if ((index + 1) % 2 == 0) {
        return true;
      }

      const $element = $(element);

      // 获取 IP 地址和端口
      const lb_role = $element.find('select').val();
      const ipAddress = $element.find('input[type="text"]').val();
      const portValue = $($element).next().find('input[type="text"]').val();

      // 验证数据
      if (ipAddress && portValue) {
        ipConfigs.push(
          {
            ip_address: ipAddress,
            port_value: parseInt(portValue),
            lb_role: lb_role,
          }
        )
      }
  });

  const _form_data = {
      cluster_name: $("#cluster_name").val(),
      protocol: $("#protocol").val(),
      service_name: $("#service_name").val(),
      discover_type: $("#discover_type").val(),
      host_write_literal: $("#host_write_literal").val(),
      ip_configs: ipConfigs,
      health_check_uri: $("#health_check_uri").val(),
      health_check_enable: $("#health_check_yes").is(":checked"),
      http_auth_uname: $("#http_auth_uname").val(),
      http_auth_passd: $("#http_auth_passd").val(),
      description: $("#description").val()
  };

  axios({
    method: "POST",
    url: _action,
    data: _form_data,
    // headers: { "Content-Type": "form-data"},
    headers: { "Content-Type": "application/json" },
  }).then((res) => {
    if (res.data.code != 200) {
      alert("失败: " + res.data.msg)

      return;
    }

    window.location.href = getQueryString("clusterName", _form_data.cluster_name);
  }).catch((err) => {
    console.error("Error", err)
    alert("失败: " + err)

    return;
  });
});

function addEndpoint(_endpoint) {
  var index = uuid();
  var htmlString = render(getTmpl('__tmpl'), { id: index, edpt: _endpoint ? _endpoint : {"host": "", "port": "", "lb_role": ""} });
  var $dom = $(htmlString);

  $('.ip-config:last').after($dom);

  add_ip_address_validation(index);
  add_port_value_validation(index);

  initChoices("#add_cluster_form", "#envoy_lb_role-" + index);

  window.initCharCounters(document);
}

$(function () {
  $("#add_cluster_form #cluster_name").on("input", function () {
    const url = new URL(window.location.href);

    if (readQueryString("clusterName") != "") {
      if (readQueryString("clusterName") != $(this).val()) {
        // 显示新建按钮
        $('#add_cluster_form button[type="submit"][value="create"]').show();
      } else {
        // 隐藏新建按钮
        $('#add_cluster_form button[type="submit"][value="create"]').hide();
      }
    }
  });

  if (typeof (__cluster_endpoints) !== "undefined") {
    for (var i = 0; i < __cluster_endpoints.length; i++) {
      addEndpoint(__cluster_endpoints[i]);
    }
  }

  $('#add_cluster_form').on('click', '#add_endpoint_span', function (e) {
    addEndpoint();
  });

  // jQuery 事件委托
  $('#add_cluster_form').on('click', '.remove_endpoint_span', function (e) {
    const index = $(this).data("index");

    var c1 = $(this).parents(".ip-config")[0];
    var c2 = $(c1).prev(".ip-config");

    // 移除字段
    add_cluster_validation.removeField("#ip_address-" + index);
    add_cluster_validation.removeField("#port_value-" + index);

    $(c1).remove();
    $(c2).remove();
  });
})
