
const add_route_validation = new JustValidateManager("#add_route_form", {
    errorFieldCssClass: "is-invalid",
    errorLabelCssClass: "text-danger",
    focusInvalidField: true,
    lockForm: true,
});

add_route_validation.addField("#route_name", [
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
    value: 65,
    errorMessage: '* 路由名称不能超过65个字符',
  },
  {
    rule: 'customRegexp',
    value: /^[a-zA-Z0-9_-]+$/,
    errorMessage: '* 只能包含字母、数字、下划线和中划线',
  },
], { errorsContainer: "#route_name_validate_container" });

function add_route_cluster_name_validation(index) {
  add_route_validation.addField("#route_map-cluster_name-" + index, [
    {
      rule: 'required',
      errorMessage: '* Cluster Name 不能为空',
    },
    {
      rule: 'minLength',
      value: 5,
      errorMessage: '* Cluster Name 至少需要5个字符',
    },
    {
      rule: 'maxLength',
      value: 65,
      errorMessage: '* Cluster Name 不能超过65个字符',
    },
    {
      rule: 'customRegexp',
      value: /^[a-zA-Z0-9_-]+$/,
      errorMessage: '* 只能包含字母、数字、下划线和中划线',
    },
  ], { errorsContainer: "#route_map-cluster_name" + index + "_validate_container" });
}

function add_cluster_weight_validation(index) {
  add_route_validation.addField("#route_map-cluster-weight-" + index, [
    {
      rule: 'required',
      errorMessage: '* 权重 不能为空',
    },
    {
      rule: 'minLength',
      value: 1,
      errorMessage: '* 权重 至少需要1个字符',
    },
    {
      rule: 'maxLength',
      value: 3,
      errorMessage: '* 权重 不能超过3个字符',
    },
    {
      rule: 'customRegexp',
      value: new RegExp('^[0-9]{1,3}$'),
      errorMessage: '* 只能输入数字',
    },
  ], { errorsContainer: "#route_map_cluster-weight" + index + "_validate_container" });
}

function add_route_from_validation(index) {
  add_route_validation.addField("#route_map-match_prefix-" + index, [
    {
      rule: 'required',
      errorMessage: '* Match Prefix 不能为空',
    },
    {
      rule: 'minLength',
      value: 1,
      errorMessage: '* Match Prefix 至少需要1个字符',
    },
    {
      rule: 'maxLength',
      value: 425,
      errorMessage: '* Match Prefix 不能超过425个字符',
    },
    {
      rule: 'customRegexp',
      value: new RegExp('^[\/^][\\w\\W]*$'),
      errorMessage: '* 请输入有效的路径（如：/info）',
    },
  ], { errorsContainer: "#route_map_match_prefix" + index + "_validate_container" });
}

function add_route_to_validation(index) {
  add_route_validation.addField("#route_map-rewrite-" + index, [
    {
      rule: 'minLength',
      value: 1,
      errorMessage: '* Rewrite 至少需要1个字符',
    },
    {
      rule: 'maxLength',
      value: 425,
      errorMessage: '* Rewrite 不能超过425个字符',
    },
    {
      rule: 'customRegexp',
      value: new RegExp('^[\/^$][\\w\\W]*$'),
      errorMessage: '* 请输入有效的路径（如：/）',
    },
  ], { errorsContainer: "#route_map_rewrite" + index + "_validate_container" });
}

function get_routes_by_name(tenantID, clusterNames, routeName) {
  cleanAllMatchRewrites();

  // 根据 routeName 查询 match rewrite
  axios({
   	method: "GET",
   	url: "/get-routes/" + tenantID + "?routeName=" + routeName,
   	// data: _form_data,
   	// headers: { "Content-Type": "form-data"},
    // headers: { "Content-Type": "application/json" },
  }).then((res) => {
    if (res.data.code != 200) {
      alert("失败: " + res.data.msg)

      return;
    }

    var countIndex = 0;

    if (res.data.data.length == 0) {
      renderAndReInitValidate(uuid(), clusterNames);
    } else {
      for (var i=0; i<res.data.data.length; i++) {
        var clusterName = res.data.data[i].cluster_name
        var route_config = JSON.parse(res.data.data[i].route_config)

        Object.keys(route_config).forEach(key => {
          renderAndReInitValidate(uuid(), clusterNames, clusterName, key, route_config[key], countIndex);
          countIndex = countIndex + 1;
        });
      }
    }
 	}).catch((err) => {
    console.error("Error", err)
  })
}

$("#add_route_form").on('submit', async (event) =>  {
  event.preventDefault();

  // 表单验证
  if (!await add_route_validation.validation.revalidate()) {
      return;
  }

  var _action=$(event.currentTarget).attr("action");
  var routeConfigs = []

  $(".route-config-wapper").each((index, element) => {
      const $element = $(element);
      const cluster_name = $element.find('select').val();
      const cluster_weight = $($element).next().find('input[type="text"]').val();
      const match_prefix = $($element).next().find('input[type="text"]').val();
      const rewrite_to = $($element).next().next().find('input[type="text"]').val();

      // 验证数据
      if (cluster_name && cluster_weight && match_prefix) {
        routeConfigs.push({
            cluster_name: cluster_name,
            cluster_weight: parseInt(cluster_weight),
            match_prefix: match_prefix,
            rewrite_to: rewrite_to
        })
      }
  });

  if (routeConfigs.length == 0) {

    return
  }

  const _form_data = {
    route_name: $("#route_name").val(),
    route_configs: routeConfigs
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

    window.location.href = getQueryString("routeName", $("#route_name").val());
  }).catch((err) => {
    console.error("Error", err)
  });
});

function cleanAllMatchRewrites() {
  $('.route-config').each(function (index, el) {
    if ($(el).attr('id') !== undefined) {
      clearValidation($(el).attr('id'))
    }
  });

  $('.route-config').remove()
}

function renderAndReInitValidate(id, clusterNames, clusterName, key, rewrite, countIndex) {
  var htmlString = render(getTmpl('__tmpl2'),
    {
      id: id,
      clusterNames: clusterNames,
      match: key,
      rewrite: rewrite
    }
  );

  var $dom = $(htmlString);

  if ($('.route-config-wapper:last').length) {
    $('.route-config-wapper:last').after($dom);
  } else {
    $('.route_name-wapper').after($dom);
  }

  // 美化 select
  initChoices($dom, '#route_map-cluster_name-' + id, clusterName);

  // 增加表单字段验证
  add_route_cluster_name_validation(id)
  add_cluster_weight_validation(id)
  add_route_from_validation(id);
  add_route_to_validation(id);

  window.initCharCounters(document);
}

function clearValidation(id) {
  add_route_validation.removeField("#route_map-cluster_name-" + id);
  add_route_validation.removeField("#route_map-match_prefix-" + id);
  add_route_validation.removeField("#route_map-rewrite-" + id);
}

$(function () {
  $('#add_route_form').on('click', '#add_route_span', function (e) {
    renderAndReInitValidate(uuid(), clusterNames);
  });

  $('#add_route_form').on('click', '.remove_route_span', function (e) {
    if (($('.route-config').length / 3) > 1) {

    } else {

      return
    }

    const index = $(this).data("index");

    var c1 = $(this).parents(".route-config")[0];
    var c2 = $(c1).prev(".route-config");
    var c3 = $(c1).prev(".route-config").prev(".route-config");

    // 清除验证
    clearValidation(index)

    // 删除元素
    $(c1).remove();
    $(c2).remove();
    $(c3).remove();
  });
})
