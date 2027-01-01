// 初始化向导页脚本（从 setup.html 外置，全站 CSP script-src 'self' 会拦截内联脚本）
(function() {
    // ---- 双语词典（T4.8：语言跟随浏览器 navigator.languages，zh*→zh、en*→en、其余兜底 zh）----
    var I18N = {
        'setup.title':                { zh: 'Team-API - 系统初始化', en: 'Team-API - System Setup' },
        'setup.subtitle':             { zh: '系统初始化设置', en: 'System Initialization' },
        'setup.desc':                 { zh: '首次使用，请创建管理员账号以开始配置系统', en: 'First time here? Create an administrator account to start configuring the system' },
        'setup.label.username':       { zh: '用户名', en: 'Username' },
        'setup.placeholder.username': { zh: '3-20位，字母/数字/下划线', en: '3-20 characters: letters, digits, or underscores' },
        'setup.label.displayName':    { zh: '显示名称', en: 'Display Name' },
        'setup.label.optional':       { zh: '(可选)', en: '(optional)' },
        'setup.placeholder.displayName': { zh: '管理员显示名称', en: 'Display name of the administrator' },
        'setup.label.password':       { zh: '密码', en: 'Password' },
        'setup.placeholder.password': { zh: '至少8位，含字母和数字', en: 'At least 8 characters with letters and digits' },
        'setup.label.confirmPassword': { zh: '确认密码', en: 'Confirm Password' },
        'setup.placeholder.confirmPassword': { zh: '再次输入密码', en: 'Enter the password again' },
        'setup.label.currency':       { zh: '本位币', en: 'Base Currency' },
        'setup.label.currencyLock':   { zh: '初始化后不可更改', en: 'Cannot be changed after setup' },
        'setup.currency.usd':         { zh: 'USD（美元）', en: 'USD (US Dollar)' },
        'setup.currency.usdHint':     { zh: '与上游模型报价对齐', en: 'Aligned with upstream model pricing' },
        'setup.currency.cny':         { zh: 'CNY（人民币）', en: 'CNY (Chinese Yuan)' },
        'setup.currency.cnyHint':     { zh: '面向国内运营', en: 'For operations in China' },
        'setup.currency.note':        { zh: '决定系统内部记账与全站显示货币，模型定价按本位币配置', en: 'Determines the currency for internal accounting and site-wide display; model pricing is configured in the base currency' },
        'setup.submit':               { zh: '初始化系统', en: 'Initialize System' },
        'setup.footer':               { zh: '初始化完成后将自动跳转至登录页面', en: 'You will be redirected to the login page after initialization' },
        'setup.loading':              { zh: '正在初始化...', en: 'Initializing...' },
        'setup.error.usernameRequired': { zh: '请输入用户名', en: 'Please enter a username' },
        'setup.error.passwordRequired': { zh: '请输入密码', en: 'Please enter a password' },
        'setup.error.passwordMismatch': { zh: '两次输入的密码不一致', en: 'The two passwords do not match' },
        'setup.error.initFailed':     { zh: '初始化失败，请重试', en: 'Initialization failed, please try again' },
        'setup.error.network':        { zh: '网络错误，请检查连接后重试', en: 'Network error, please check your connection and try again' }
    };

    // 语言检测：navigator.languages 逐个匹配（zh*→zh、en*→en），全不命中兜底 zh
    function detectLang() {
        var candidates = navigator.languages || [navigator.language || 'zh-CN'];
        for (var i = 0; i < candidates.length; i++) {
            var tag = String(candidates[i] || '').toLowerCase();
            if (tag.indexOf('zh') === 0) return 'zh';
            if (tag.indexOf('en') === 0) return 'en';
        }
        return 'zh';
    }

    var lang = detectLang();

    // 按词典替换 data-i18n 文本与 data-i18n-placeholder 占位提示，并同步 <html lang>
    function applyI18n() {
        document.documentElement.lang = lang === 'en' ? 'en-US' : 'zh-CN';
        var nodes = document.querySelectorAll('[data-i18n]');
        for (var i = 0; i < nodes.length; i++) {
            var entry = I18N[nodes[i].getAttribute('data-i18n')];
            if (entry) nodes[i].textContent = entry[lang];
        }
        var placeholders = document.querySelectorAll('[data-i18n-placeholder]');
        for (var j = 0; j < placeholders.length; j++) {
            var ph = I18N[placeholders[j].getAttribute('data-i18n-placeholder')];
            if (ph) placeholders[j].setAttribute('placeholder', ph[lang]);
        }
    }
    applyI18n();

    var form = document.getElementById('setupForm');
    var errorArea = document.getElementById('errorArea');
    var errorText = document.getElementById('errorText');
    var submitBtn = document.getElementById('submitBtn');

    function t(key) {
        var entry = I18N[key];
        return entry ? entry[lang] : key;
    }

    function showError(msg) {
        errorText.textContent = msg;
        errorArea.classList.add('visible');
    }

    function hideError() {
        errorArea.classList.remove('visible');
    }

    function setLoading(loading) {
        submitBtn.disabled = loading;
        if (loading) {
            submitBtn.innerHTML = '<span class="spinner"></span>' + t('setup.loading');
        } else {
            submitBtn.textContent = t('setup.submit');
        }
    }

    // 本位币选择卡片高亮联动
    var currencyOptions = document.querySelectorAll('.currency-option');
    function syncCurrencyHighlight() {
        var selected = document.querySelector('input[name="currency"]:checked');
        currencyOptions.forEach(function(opt) {
            opt.classList.toggle('selected', opt.querySelector('input').value === selected.value);
        });
    }
    currencyOptions.forEach(function(opt) {
        opt.querySelector('input').addEventListener('change', syncCurrencyHighlight);
    });
    syncCurrencyHighlight();

    form.addEventListener('submit', function(e) {
        e.preventDefault();
        hideError();

        var username = document.getElementById('username').value.trim();
        var displayName = document.getElementById('displayName').value.trim();
        var password = document.getElementById('password').value;
        var confirmPassword = document.getElementById('confirmPassword').value;
        var currency = document.querySelector('input[name="currency"]:checked').value;

        if (!username) {
            showError(t('setup.error.usernameRequired'));
            document.getElementById('username').focus();
            return;
        }
        if (!password) {
            showError(t('setup.error.passwordRequired'));
            document.getElementById('password').focus();
            return;
        }
        if (password !== confirmPassword) {
            showError(t('setup.error.passwordMismatch'));
            document.getElementById('confirmPassword').focus();
            return;
        }

        setLoading(true);

        // Accept-Language 与页面语言一致：服务端按同一语言渲染响应文案
        fetch('/api/setup/initialize', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'Accept-Language': lang === 'en' ? 'en-US' : 'zh-CN'
            },
            body: JSON.stringify({
                username: username,
                displayName: displayName,
                password: password,
                confirmPassword: confirmPassword,
                currency: currency
            })
        })
        .then(function(res) { return res.json(); })
        .then(function(data) {
            if (data.code === 0) {
                window.location.href = '/admin/#/admin/login';
            } else {
                showError(data.message || t('setup.error.initFailed'));
                setLoading(false);
            }
        })
        .catch(function() {
            showError(t('setup.error.network'));
            setLoading(false);
        });
    });
})();
