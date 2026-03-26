class JustValidateManager {
    constructor(formSelector, options) {
        this.formSelector = formSelector;
        this.options = options;
        this.validation = null;
        this.fields = new Map();
        this.init();
    }

    init() {
        if (this.validation) {
            this.validation.destroy();
        }

        this.validation = new JustValidate(this.formSelector, this.options);

        // 重新添加所有字段
        this.fields.forEach((config, selector) => {
            this.validation.addField(selector, config.rules, config.errorContainer);
        });
    }

    async revalidate() {
      this.validation.revalidate()
    }

    addField(selector, rules, errorContainer = {}) {
        this.fields.set(selector, { rules, errorContainer });
        if (this.validation) {
            this.validation.addField(selector, rules, errorContainer);
        }
    }

    removeField(selector) {
        if (this.fields.has(selector)) {
            this.fields.delete(selector);
            this.init(); // 重新初始化
        }
    }

    hasField(selector) {
        return this.fields.has(selector);
    }

    destroy() {
        if (this.validation) {
            this.validation.destroy();
            this.validation = null;
        }
        this.fields.clear();
    }
}
