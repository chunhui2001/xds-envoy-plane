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

$("#add_listener_form").on('submit', async (event) =>  {
  event.preventDefault();

  // 表单验证
  if (!await add_listener_validation.validation.revalidate()) {

      return;
  }

  var _action=$(event.currentTarget).attr("action");

  const formData = new FormData();

  formData.append("listener_name", $("#listener_name").val());
  formData.append("listener_port", parseInt($("#listener_port").val()));
  formData.append("protocol", $("#protocol").val());
  formData.append("route_name", $("#route_name").val());
  formData.append("description", $("#description").val());

  // // 文件
  // const certFile = $("#tls-crt-file")[0].files[0];
  // const keyFile = $("#tls-key-file")[0].files[0];

  // if (certFile) {
  //     formData.append("tls_crt_file", certFile);
  // }

  // if (keyFile) {
  //     formData.append("tls_key_file", keyFile);
  // }

  axios({
    method: "POST",
    url: _action,
    data: formData,
    // headers: { "Content-Type": "form-data"},
    // headers: { "Content-Type": "application/json" },
  }).then((res) => {
    if (res.data.code != 200) {
      alert("失败: " + res.data.msg)

      return;
    }

    window.location.href = getQueryString("listenerName", $("#listener_name").val());
  }).catch((err) => {
    console.error("Error", err)
  });
});
