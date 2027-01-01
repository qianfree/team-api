// 落地页脚本（从 landing.html 外置，全站 CSP script-src 'self' 会拦截内联脚本）
(function () {
    // ---- 双语词典（T4.8：语言跟随浏览器 navigator.languages，zh*→zh、en*→en、其余兜底 zh）----
    var I18N = {
        'landing.title':         { zh: 'Team-API · 企业级大模型 API 网关', en: 'Team-API · Enterprise LLM API Gateway' },
        'landing.subtitle':      { zh: '企业级大模型 API 网关', en: 'Enterprise LLM API Gateway' },
        'landing.intro':         { zh: '统一接入 OpenAI / Claude / Gemini 等主流大模型，为多租户提供 API Key 管理与计费能力', en: 'Unified access to mainstream LLMs such as OpenAI / Claude / Gemini, with multi-tenant API key management and billing' },
        'landing.entry.admin':   { zh: '管理后台', en: 'Admin Console' },
        'landing.entry.adminHint': { zh: '平台运营', en: 'For platform operations' },
        'landing.entry.tenant':  { zh: '租户控制台', en: 'Tenant Console' },
        'landing.entry.tenantHint': { zh: '组织使用', en: 'For organizations' },
        'landing.devHint':       { zh: '开发环境请通过 Vite 访问', en: 'In development, access the frontends via Vite' },
        'landing.devAdmin':      { zh: '管理后台 :4001', en: 'Admin Console :4001' },
        'landing.devTenant':     { zh: '租户控制台 :4002', en: 'Tenant Console :4002' }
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

    // 按词典替换 data-i18n 文本，并同步 <html lang>（系统未初始化判断在服务端守卫，
    // 本页语言检测纯客户端进行）
    document.documentElement.lang = lang === 'en' ? 'en-US' : 'zh-CN';
    var nodes = document.querySelectorAll('[data-i18n]');
    for (var i = 0; i < nodes.length; i++) {
        var entry = I18N[nodes[i].getAttribute('data-i18n')];
        if (entry) nodes[i].textContent = entry[lang];
    }

    // 开发环境前端 Vite 开发服务器地址（管理后台 :4001 / 租户控制台 :4002），按当前 hostname 动态拼接
    var host = window.location.hostname || 'localhost';
    var admin = document.getElementById('dev-admin');
    var tenant = document.getElementById('dev-tenant');
    if (admin) admin.href = 'http://' + host + ':4001';
    if (tenant) tenant.href = 'http://' + host + ':4002';
})();
