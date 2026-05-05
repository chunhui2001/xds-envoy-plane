temp = `
<div class="tw:space-y-1 ip-config">
  <div class="tw:flex">
      <div>
          <label for="envoy_lb_role-{{ id }}" class="cp-label" style="margin-bottom: 4px;">Envoy LB Role</label>
          <select id="envoy_lb_role-{{ id }}" name="envoy_lb_role-{{ id }}" class="cp-input">
            <option value="normal">NORMAL(默认)</option>
            <option value="internal">INTERNAL(对内)</option>
            <option value="external">EXTERNAL(对外)</option>
          </select>
      </div>
      <div class=" tw:flex-1">
          <label for="ip_address-{{ id }}" class="cp-label" style="margin-bottom: 4px;">IP Address OR 域名</label>
          <input id="ip_address-{{ id }}" name="ip_configs['{{ id }}'][ip_address]" type="text" class="cp-input tw:flex-1 ip_address"
              data-count="true"
              data-max="50"
              aria-describedby="ip_address{{ id }}-counter"
              placeholder="请输入IP地址" />
      </div>
  </div>

  <div class="cp-text-validate">
      <div id="ip_address-{{ id }}_validate_container" class="cp-text-error"></div>
      <div id="ip_address{{ id }}-counter" class="char-counter ok" aria-live="polite">0/50</div>
  </div>
</div>

<div class="tw:space-y-1 ip-config">
    <label for="port_value-{{ id }}" class="cp-label">PortValue</label>
    <div class="tw:flex tw:justify-around tw:items-center tw:space-x-2">
      <div class="tw:w-full">
        <div class="tw:items-center tw:space-x-2">
          <input id="port_value-{{ id }}" name="ip_configs['{{ id }}'][port_value]" type="text" class="cp-input"
          data-count="true"
          maxlength="50"
          aria-describedby="port_value{{ id }}-counter"
          placeholder="请输入端口" />
        </div>

        <div class="cp-text-validate">
            <div id="port_value-{{ id }}_validate_container" class="cp-text-error"></div>
            <div id="port_value{{ id }}-counter" class="char-counter ok" aria-live="polite">0/50</div>
        </div>
      </div>
      <div>
        <i class="bi bi-dash-square-dotted remove_endpoint_span" data-index='{{ id }}'></i>
        <div>
          &nbsp;
        </div>
      </div>
    </div>
</div>`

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
    value: /^(?:(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}|(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?))$/,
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
      value: /^(?:(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}|[a-zA-Z0-9_-]{2,}|(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?))$/,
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

  var _action=$(event.currentTarget).attr("action");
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

    alert("成功")
  }).catch((err) => {
    console.error("Error", err)
  });
});

$(function () {
  $('#add_cluster_form').on('click', '#add_endpoint_span', function (e) {
    var index = uuid();
    var htmlString = render(temp, { id: index });
    var $dom = $(htmlString);

    $('.ip-config:last').after($dom);

    add_ip_address_validation(index);
    add_port_value_validation(index);

    initChoices("#add_cluster_form", "#envoy_lb_role-" + index);

    window.initCharCounters(document);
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
