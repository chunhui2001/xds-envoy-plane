(function () {
    'use strict';

  /**
    * 初始化计数器：自动查找带 data-count="true" 的 input/textarea
    * 支持 maxlength 属性或 data-max 自定义属性。
    * 警告阈值：接近上限的百分比（这里设置为 0.10 -> 10%）。
    */
  const WARN_THRESHOLD = 0.10;

  function initCharCounters(root = document) {
        const elems = Array.from(root.querySelectorAll('[data-count="true"]'));

        elems.forEach(el => {
            // 找到对应的计数显示元素（aria-describedby 推荐指向这个 ID）
            const describedBy = el.getAttribute('aria-describedby');
            let counterEl = describedBy ? document.getElementById(describedBy) : null;

            // 如果 aria-describedby 没设置，尝试查找下一个 sibling
            if (!counterEl) {
                const next = el.nextElementSibling;
                if (next && next.classList.contains('char-counter')) counterEl = next;
            }

            // 获取最大长度：优先使用 maxlength 属性，再使用 data-max
            const maxlengthAttr = el.getAttribute('maxlength');
            const dataMaxAttr = el.getAttribute('data-max');
            const max = maxlengthAttr ? parseInt(maxlengthAttr, 10) : (dataMaxAttr ? parseInt(dataMaxAttr, 10) : null);

            // 防止 NaN
            const maximum = Number.isFinite(max) ? max : null;

            // 更新函数
            function update() {
                const value = el.value || '';
                const len = Array.from(value).length; // 正确处理 Unicode 符号（Grapheme not fully handled, but good enough)

                if (maximum !== null) {
                    counterEl.textContent = `${len}/${maximum}`;
                    counterEl.classList.remove('ok','warn','exceed');

                    if (len > maximum) {
                        counterEl.classList.add('exceed');
                    } else {
                        const remain = maximum - len;

                        if (remain <= Math.ceil(maximum * WARN_THRESHOLD)) {
                            // counterEl.classList.add('warn');
                        } else {
                            counterEl.classList.add('ok');
                        }
                    }
                } else {
                    // 如果没有最大值，显示仅当前长度
                    counterEl.textContent = `${len}`;
                    counterEl.classList.remove('ok','warn','exceed');
                    counterEl.classList.add('ok');
                }
            }

            // 在输入、粘贴、剪切、删除等事件时更新
            el.addEventListener('input', update);
            el.addEventListener('change', update);
            el.addEventListener('paste', () => {
                // 粘贴之后短延时再更新（因为 value 变更异步）
                setTimeout(update, 0);
            });

            // 初始更新
            update();
        });
    }

    // 页面加载完成后初始化
    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', () => initCharCounters(document));
    } else {
        initCharCounters(document);
    }

    // 如果你的页面是动态加入表单（例如通过 AJAX），可以调用：
    // initCharCounters(newlyAddedElement);
    window.initCharCounters = initCharCounters;
})();
