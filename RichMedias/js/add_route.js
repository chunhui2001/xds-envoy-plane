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
      errorMessage: '* 权重不能为空',
    },
    {
      rule: 'customRegexp',
      // 1~100
      value: /^(100|[1-9][0-9]?)$/,
      errorMessage: '* 只能输入 1~100 的整数',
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

function eachMatchRewrite(route_config, fn) {
  if (Array.isArray(route_config)) {
    route_config.forEach(function (item) {
      if (Array.isArray(item)) {
        fn(item[0], item[1] == null ? "" : item[1]);
        return;
      }
      if (item && typeof item === "object") {
        fn(item.match_prefix, item.rewrite_to == null ? "" : item.rewrite_to);
      }
    });
    return;
  }

  if (route_config && typeof route_config === "object") {
    Object.keys(route_config).forEach(function (key) {
      fn(key, route_config[key]);
    });
  }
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
        var clusterWeight = res.data.data[i].cluster_weight
        var route_config = JSON.parse(res.data.data[i].route_config)

        eachMatchRewrite(route_config, function (matchPrefix, rewriteTo) {
          renderAndReInitValidate(uuid(), clusterNames, clusterName, clusterWeight, matchPrefix, rewriteTo, countIndex);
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

  const submitter = event.originalEvent.submitter;
  const value = submitter ? submitter.value : null;

  var _action=$(event.currentTarget).attr("action");

  if (value == "update") {
    if (!await showConfirm("确定更新吗？", submitter)) {
      return;
    }

    _action = _action + "?routeName=" + readQueryString("routeName");
  }

  var routeConfigs = []

  $(".route-config-wapper").each((index, element) => {
      const $element = $(element);
      const cluster_name = $element.find('select.clusterName').val();
      const cluster_weight = $($element).find('input[type="text"].clusterWeight').val();
      const match_prefix = $($element).find('input[type="text"].matchPrefix').val();
      const rewrite_to = $($element).find('input[type="text"].rewriteTo').val();

      // 验证数据
    if (cluster_name && cluster_weight && match_prefix) {

      routeConfigs.push(
        {
            cluster_name: cluster_name,
            cluster_weight: parseInt(cluster_weight),
            match_prefix: match_prefix,
            rewrite_to: rewrite_to
        }
      )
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

function renderAndReInitValidate(id, clusterNames, clusterName, clusterWeight, key, rewrite, countIndex) {
  var htmlString = render(getTmpl('__tmpl2'),
    {
      id: id,
      clusterNames: clusterNames,
      clusterWeight: clusterWeight,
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
  add_route_validation.removeField("#route_map-cluster-weight-" + id);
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

    var c1 = $(this).parents(".route-config-wapper")[0];

    // 清除验证
    clearValidation(index)

    // 删除元素
    $(c1).remove();
  });
})

// 拖拽排序
;(function () {
  var dragSrc = null;

  function onDragStart(e) {
    dragSrc = this;
    e.originalEvent.dataTransfer.effectAllowed = 'move';
    $(this).css('opacity', '0.4');
  }

  function onDragEnd(e) {
    $(this).css('opacity', '');
    $('.route-config-wapper').removeClass('drag-over');
  }

  function onDragOver(e) {
    e.preventDefault();
    e.originalEvent.dataTransfer.dropEffect = 'move';
    // dragover 在指针所在行上持续触发。子元素上的 dragleave 会把高亮清掉，
    // 这里按当前行重新标上，拖到哪一行就一直能看出来。
    $('.route-config-wapper').not(this).removeClass('drag-over');
    $(this).addClass('drag-over');
    return false;
  }

  function onDragEnter(e) {
    $(this).addClass('drag-over');
  }

  function onDragLeave(e) {
    var related = e.originalEvent.relatedTarget;
    if (related && this.contains(related)) {
      return;
    }
    $(this).removeClass('drag-over');
  }

  function onDrop(e) {
    e.stopPropagation();
    $(this).removeClass('drag-over');

    if (dragSrc === this) return false;

    var $src = $(dragSrc);
    var $dst = $(this);

    // 判断拖动方向，决定插入位置
    var srcIndex = $src.index('.route-config-wapper');
    var dstIndex = $dst.index('.route-config-wapper');

    if (srcIndex < dstIndex) {
      $src.insertAfter($dst);
    } else {
      $src.insertBefore($dst);
    }

    return false;
  }

  function bindDragEvents($el) {
    $el.on('dragstart', onDragStart)
       .on('dragend',   onDragEnd)
       .on('dragover',  onDragOver)
       .on('dragenter', onDragEnter)
       .on('dragleave', onDragLeave)
       .on('drop',      onDrop);
  }

  // 对已存在的元素绑定（页面加载后动态渲染的在 renderAndReInitValidate 中追加绑定）
  $(document).on('dragstart', '.route-config-wapper', onDragStart)
             .on('dragend',   '.route-config-wapper', onDragEnd)
             .on('dragover',  '.route-config-wapper', onDragOver)
             .on('dragenter', '.route-config-wapper', onDragEnter)
             .on('dragleave', '.route-config-wapper', onDragLeave)
             .on('drop',      '.route-config-wapper', onDrop);
}())
