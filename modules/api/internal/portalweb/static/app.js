/* ==========================================================================
   Nascer do Sol — Portal (core: API, router, landing, login, shell)
   Vanilla JS, no build step, no external dependencies.
   ========================================================================== */
(function () {
  'use strict';

  /* ------------------------------------------------------------------------
     Icons (inline SVG, trusted constants)
     ------------------------------------------------------------------------ */
  var ICONS = {
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>',
    dashboard: '<rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/>',
    wallet: '<path d="M3 7a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M3 9h18"/><circle cx="16.5" cy="13.5" r="1"/>',
    shop: '<path d="M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4Z"/><path d="M3 6h18"/><path d="M16 10a4 4 0 0 1-8 0"/>',
    box: '<path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="m3.3 7 8.7 5 8.7-5"/><path d="M12 22V12"/>',
    paw: '<circle cx="11" cy="4" r="2"/><circle cx="18" cy="8" r="2"/><circle cx="20" cy="16" r="2"/><circle cx="4" cy="8" r="2"/><path d="M9 10a5 5 0 0 1 5 5v3.5a3.5 3.5 0 0 1-7 0V15a5 5 0 0 1 2-5Z"/>',
    heart: '<path d="M19 14c1.49-1.46 3-3.21 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.76 0-3 .5-4.5 2-1.5-1.5-2.74-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4.05 3 5.5l7 7Z"/>',
    pickaxe: '<path d="m14 12 7 7"/><path d="M10 6a8 8 0 0 0-7 7"/><path d="m5 11 8-8 2 2-8 8z"/><path d="M3 21l7-7"/>',
    shield: '<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10Z"/>',
    poll: '<path d="M4 20V10"/><path d="M10 20V4"/><path d="M16 20v-7"/><path d="M22 20H2"/>',
    bell: '<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>',
    compass: '<circle cx="12" cy="12" r="10"/><path d="m16.2 7.8-2.9 6.5-6.5 2.9 2.9-6.5z"/>',
    users: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/>',
    megaphone: '<path d="m3 11 18-5v12L3 13v-2Z"/><path d="M11.6 16.8a3 3 0 1 1-5.8-1.6"/>',
    book: '<path d="M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2z"/><path d="M22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z"/>',
    sliders: '<path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6"/>',
    history: '<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l3 2"/>',
    logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/>',
    menu: '<path d="M4 6h16M4 12h16M4 18h16"/>',
    copy: '<rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>',
    close: '<path d="M18 6 6 18M6 6l12 12"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    trash: '<path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/><path d="M10 11v6M14 11v6"/>',
    edit: '<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/>',
    search: '<circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/>',
    lock: '<rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>',
    check: '<path d="M20 6 9 17l-5-5"/>',
    sparkles: '<path d="m12 3-1.9 5.8a2 2 0 0 1-1.3 1.3L3 12l5.8 1.9a2 2 0 0 1 1.3 1.3L12 21l1.9-5.8a2 2 0 0 1 1.3-1.3L21 12l-5.8-1.9a2 2 0 0 1-1.3-1.3Z"/>',
    trophy: '<path d="M6 9H4.5a2.5 2.5 0 0 1 0-5H6"/><path d="M18 9h1.5a2.5 2.5 0 0 0 0-5H18"/><path d="M4 22h16"/><path d="M10 14.66V17c0 .55-.47.98-.97 1.21C7.85 18.75 7 20.24 7 22"/><path d="M14 14.66V17c0 .55.47.98.97 1.21C16.15 18.75 17 20.24 17 22"/><path d="M18 2H6v7a6 6 0 0 0 12 0V2Z"/>',
    clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
    calendar: '<rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/>',
    sword: '<path d="M14.5 17.5 3 6V3h3l11.5 11.5"/><path d="m13 19 6-6"/><path d="m16 16 4 4"/><path d="m19 21 2-2"/>',
    cube: '<path d="M12 2 3 7v10l9 5 9-5V7Z"/><path d="m3 7 9 5 9-5"/><path d="M12 12v10"/>',
    database: '<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/><path d="M3 12c0 1.66 4 3 9 3s9-1.34 9-3"/>',
    'arrow-right': '<path d="M5 12h14M13 6l6 6-6 6"/>',
    'arrow-left': '<path d="M19 12H5M11 18l-6-6 6-6"/>',
    info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
    alert: '<path d="m21.7 18-8-14a2 2 0 0 0-3.4 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.7-3Z"/><path d="M12 9v4M12 17h.01"/>',
    refresh: '<path d="M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-15 6.7L3 16"/><path d="M3 21v-5h5"/>',
    external: '<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>',
    home: '<path d="m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/><path d="M9 22V12h6v10"/>',
    'chevron-down': '<path d="m6 9 6 6 6-6"/>',
    send: '<path d="m22 2-7 20-4-9-9-4Z"/><path d="M22 2 11 13"/>',
    user: '<path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>',
    diamond: '<path d="m6 3 12 0 3 6-9 12L3 9Z"/><path d="M3 9h18"/>',
    key: '<circle cx="7.5" cy="15.5" r="4.5"/><path d="m10.5 12.5 8-8M17 6l3 3M14.5 8.5l3 3"/>',
    gift: '<rect x="3" y="8" width="18" height="4" rx="1"/><path d="M12 8v13M5 12v7a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-7"/><path d="M7.5 8a2.5 2.5 0 0 1 0-5C10 3 12 8 12 8s2-5 4.5-5a2.5 2.5 0 0 1 0 5"/>',
    globe: '<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10Z"/>',
    message: '<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2Z"/>',
    fire: '<path d="M12 22c4 0 7-2.7 7-6.5 0-3-2-5.5-4-7.5-1 2-2 3-3 3.5 0-2-1-5.5-3-8-1 3-4 6-4 11C5 19 8 22 12 22Z"/>'
  };

  function icon(name, size) {
    var inner = ICONS[name] || ICONS.sparkles;
    var s = typeof size === 'number' ? size : 18;
    return '<svg width="' + s + '" height="' + s + '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + inner + '</svg>';
  }

  /* ------------------------------------------------------------------------
     State & namespace
     ------------------------------------------------------------------------ */
  var state = {
    me: null,
    sessionLoaded: false,
    renderToken: 0,
    activeRank: 'wallet',
    unread: 0
  };

  var PORTAL_TABS = [
    { id: 'overview', label: 'Visão geral', icon: 'dashboard', subtitle: 'Resumo da sua conta, estatísticas e progresso no Nascer do Sol.' },
    { id: 'wallet', label: 'Carteira', icon: 'wallet', subtitle: 'Saldo NDSCoins, extrato, Pix, bônus e recompensas.' },
    { id: 'shop', label: 'Loja', icon: 'shop', subtitle: 'Seus anúncios, compras, vendas, banca e pedidos.' },
    { id: 'storage', label: 'Itens', icon: 'box', subtitle: 'Baú virtual e backpack sincronizados com o jogo.' },
    { id: 'pets', label: 'Pets', icon: 'paw', subtitle: 'Catálogo de pets, habilidades e compras.' },
    { id: 'hearts', label: 'Corações', icon: 'heart', subtitle: 'Corações colecionáveis que você possui.' },
    { id: 'professions', label: 'Profissões', icon: 'pickaxe', subtitle: 'Sua profissão principal, nível e experiência.' },
    { id: 'guild', label: 'Guilda', icon: 'shield', subtitle: 'Sua guilda, membros, mensagens e convites.' },
    { id: 'polls', label: 'Enquetes', icon: 'poll', subtitle: 'Enquetes da comunidade — vote e acompanhe os resultados.' },
    { id: 'inbox', label: 'Avisos', icon: 'bell', subtitle: 'Notificações e novidades da sua conta.' },
    { id: 'dimensions', label: 'Dimensões', icon: 'compass', subtitle: 'Preços das passagens e histórico de sessões.' }
  ];

  var ADMIN_TABS = [
    { id: 'overview', label: 'Visão geral', icon: 'dashboard', subtitle: 'Métricas do servidor, gráficos, vendas recentes e auditoria.' },
    { id: 'players', label: 'Jogadores', icon: 'users', subtitle: 'Busca de jogadores, estatísticas e ajuste de carteira.' },
    { id: 'polls', label: 'Enquetes', icon: 'poll', subtitle: 'Crie, edite, encerre e remova enquetes da comunidade.' },
    { id: 'notices', label: 'Avisos', icon: 'megaphone', subtitle: 'Avisos globais ou direcionados para um jogador.' },
    { id: 'changelog', label: 'Changelog', icon: 'book', subtitle: 'Notas de atualização publicadas no site.' },
    { id: 'listings', label: 'Loja', icon: 'shop', subtitle: 'Anúncios da loja entre jogadores (ativos e removidos).' },
    { id: 'settings', label: 'Configurações', icon: 'sliders', subtitle: 'Central de domínio: economia, moeda, corações, profissões e servidor.' },
    { id: 'audit', label: 'Auditoria', icon: 'history', subtitle: 'Registro de ações administrativas e alterações auditadas.' }
  ];

  var NDS = {
    state: state,
    portalTabs: PORTAL_TABS,
    adminTabs: ADMIN_TABS,
    portalLoaders: {},
    adminLoaders: {},
    icon: icon,
    esc: escapeHtml,
    api: api,
    ApiError: ApiError,
    toast: toast,
    openModal: openModal,
    closeModal: closeModal,
    confirmDialog: confirmDialog,
    navigate: navigate,
    handleGuardedError: handleGuardedError,
    loadTab: loadTab,
    setLoading: setLoading,
    renderError: renderError,
    emptyState: emptyState,
    copyText: copyText,
    attachCopyButtons: attachCopyButtons,
    safeColor: safeColor,
    badge: badge,
    formatNumber: formatNumber,
    formatCoins: formatCoins,
    formatCoinsPlain: formatCoinsPlain,
    formatDuration: formatDuration,
    formatDistanceCm: formatDistanceCm,
    formatDate: formatDate,
    formatDateOnly: formatDateOnly,
    formatYmd: formatYmd,
    formatRelative: formatRelative,
    humanize: humanize,
    professionLabel: professionLabel,
    dimensionLabel: dimensionLabel,
    priceModeLabel: priceModeLabel,
    setUnreadBadge: setUnreadBadge,
    brandHTML: brandHTML,
    toNumber: toNumber,
    asArray: asArray,
    plural: plural
  };
  window.NDS = NDS;

  /* ------------------------------------------------------------------------
     Escaping & formatting helpers
     ------------------------------------------------------------------------ */
  function escapeHtml(value) {
    if (value === null || value === undefined) return '';
    return String(value)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function asArray(value) {
    return Array.isArray(value) ? value : [];
  }

  function toNumber(value) {
    if (typeof value === 'number') return Number.isFinite(value) ? value : null;
    if (typeof value === 'string' && value.trim() !== '') {
      var parsed = Number(value);
      return Number.isFinite(parsed) ? parsed : null;
    }
    return null;
  }

  var numberFmt = new Intl.NumberFormat('pt-BR');
  var decimalFmt = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 2 });
  var dateFmt = new Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' });
  var dateOnlyFmt = new Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric' });

  function formatNumber(value, fallback) {
    var n = toNumber(value);
    if (n === null) return fallback === undefined ? '—' : fallback;
    return numberFmt.format(n);
  }

  function formatCoinsPlain(value, fallback) {
    var n = toNumber(value);
    if (n === null) return fallback === undefined ? '—' : fallback;
    return numberFmt.format(n) + ' NDSCoins';
  }

  function formatCoins(value, fallback) {
    var n = toNumber(value);
    if (n === null) return escapeHtml(fallback === undefined ? '—' : fallback);
    return '<span class="coins">' + numberFmt.format(n) + '<span class="coin-unit"> NDSCoins</span></span>';
  }

  function formatDuration(value, fallback) {
    var s = toNumber(value);
    if (s === null || s < 0) return fallback === undefined ? '—' : fallback;
    var total = Math.floor(s);
    if (total < 60) return total + 's';
    var days = Math.floor(total / 86400);
    var hours = Math.floor((total % 86400) / 3600);
    var mins = Math.floor((total % 3600) / 60);
    if (days > 0) return days + 'd ' + hours + 'h';
    if (hours > 0) return hours + 'h ' + mins + 'min';
    return mins + 'min';
  }

  function formatDistanceCm(value, fallback) {
    var cm = toNumber(value);
    if (cm === null || cm < 0) return fallback === undefined ? '—' : fallback;
    var meters = cm / 100;
    if (meters < 1000) return decimalFmt.format(meters) + ' m';
    return decimalFmt.format(meters / 1000) + ' km';
  }

  function parseDate(value) {
    if (!value || typeof value !== 'string') return null;
    var d = new Date(value);
    return isNaN(d.getTime()) ? null : d;
  }

  function formatDate(value, fallback) {
    var d = parseDate(value);
    return d ? dateFmt.format(d) : (fallback === undefined ? '—' : fallback);
  }

  function formatDateOnly(value, fallback) {
    var d = parseDate(value);
    return d ? dateOnlyFmt.format(d) : (fallback === undefined ? '—' : fallback);
  }

  function formatYmd(value, fallback) {
    if (typeof value !== 'string') return fallback === undefined ? '—' : fallback;
    var m = /^(\d{4})-(\d{2})-(\d{2})/.exec(value);
    if (!m) return fallback === undefined ? '—' : fallback;
    var d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
    if (isNaN(d.getTime())) return fallback === undefined ? '—' : fallback;
    return dateOnlyFmt.format(d);
  }

  function formatRelative(value, fallback) {
    var d = parseDate(value);
    if (!d) return fallback === undefined ? '—' : fallback;
    var diff = Math.round((Date.now() - d.getTime()) / 1000);
    var future = diff < 0;
    var abs = Math.abs(diff);
    var text;
    if (abs < 45) text = 'agora';
    else if (abs < 3600) text = Math.round(abs / 60) + ' min';
    else if (abs < 86400) text = Math.round(abs / 3600) + ' h';
    else if (abs < 2592000) text = Math.round(abs / 86400) + ' d';
    else if (abs < 31536000) text = Math.round(abs / 2592000) + ' meses';
    else text = Math.round(abs / 31536000) + ' anos';
    if (text === 'agora') return 'agora';
    return future ? 'em ' + text : 'há ' + text;
  }

  function formatRemaining(value) {
    var d = parseDate(value);
    if (!d) return '';
    var diff = d.getTime() - Date.now();
    if (diff <= 0) return 'encerrado';
    var s = Math.floor(diff / 1000);
    var days = Math.floor(s / 86400);
    var hours = Math.floor((s % 86400) / 3600);
    var mins = Math.floor((s % 3600) / 60);
    var secs = s % 60;
    if (days > 0) return days + 'd ' + hours + 'h ' + mins + 'min';
    if (hours > 0) return hours + 'h ' + mins + 'min';
    if (mins > 0) return mins + 'min ' + secs + 's';
    return secs + 's';
  }

  function updateCountdowns() {
    var nodes = document.querySelectorAll('[data-expires]');
    if (!nodes.length) return;
    nodes.forEach(function (el) {
      var next = formatRemaining(el.getAttribute('data-expires'));
      if (next && el.textContent !== next) el.textContent = next;
    });
  }

  function humanize(value) {    if (value === null || value === undefined || value === '') return '—';
    var s = String(value).replace(/[_-]+/g, ' ').trim();
    if (!s) return '—';
    return s.charAt(0).toUpperCase() + s.slice(1);
  }

  var PROFESSION_LABELS = {
    lumberjack: 'Lenhador',
    miner: 'Minerador',
    minerador: 'Minerador',
    farmer: 'Fazendeiro',
    fisher: 'Pescador',
    butcher: 'Açougueiro',
    florist: 'Floricultor',
    shepherd: 'Pastor',
    hunter: 'Caçador',
    archer: 'Arqueiro',
    armorer: 'Armeiro',
    toolsmith: 'Ferreiro de ferramentas',
    blacksmith: 'Ferreiro',
    cook: 'Cozinheiro',
    alchemist: 'Alquimista',
    enchanter: 'Encantador'
  };

  function professionLabel(value) {
    if (value === null || value === undefined || value === '') return '—';
    var key = String(value).toLowerCase().replace(/\s+/g, '_');
    return PROFESSION_LABELS[key] || humanize(value);
  }

  function dimensionLabel(value) {
    var key = String(value || '').toLowerCase();
    if (key === 'nether') return 'Nether';
    if (key === 'end') return 'End';
    if (key === 'overworld') return 'Overworld';
    return humanize(value);
  }

  function priceModeLabel(mode) {
    var key = String(mode || '').toLowerCase();
    if (key === 'unit' || key === 'per_unit' || key === 'unidade') return 'Por unidade';
    if (key === 'wholesale' || key === 'lot' || key === 'total' || key === 'stack' || key === 'bulk' || key === 'lote') return 'Lote fechado';
    return humanize(mode);
  }

  function plural(count, one, many) {
    var n = toNumber(count);
    if (n === null) return '—';
    return formatNumber(n) + ' ' + (n === 1 ? one : many);
  }

  function safeColor(value, fallback) {
    var fb = fallback || '#f5c451';
    if (typeof value !== 'string') return fb;
    var s = value.trim();
    if (/^#[0-9a-fA-F]{3}$/.test(s) || /^#[0-9a-fA-F]{4}$/.test(s) || /^#[0-9a-fA-F]{6}$/.test(s) || /^#[0-9a-fA-F]{8}$/.test(s)) return s;
    if (/^[a-zA-Z]{3,20}$/.test(s)) return s;
    return fb;
  }

  function badge(text, tone) {
    var allowed = ['gold', 'ok', 'warn', 'danger', 'info', 'muted'];
    var cls = allowed.indexOf(tone) >= 0 ? tone : 'muted';
    return '<span class="badge badge-' + cls + '">' + escapeHtml(text) + '</span>';
  }

  /* ------------------------------------------------------------------------
     API client
     ------------------------------------------------------------------------ */
  function ApiError(message, status) {
    this.name = 'ApiError';
    this.message = message || 'Erro inesperado.';
    this.status = status || 0;
  }
  ApiError.prototype = Object.create(Error.prototype);
  ApiError.prototype.constructor = ApiError;

  function defaultStatusMessage(status) {
    if (status === 400) return 'Dados inválidos. Verifique os campos e tente novamente.';
    if (status === 401) return 'Sessão expirada ou inválida. Entre novamente.';
    if (status === 403) return 'Você não tem permissão para acessar este recurso.';
    if (status === 404) return 'Recurso não encontrado.';
    if (status === 409) return 'Não foi possível concluir: conflito com o estado atual.';
    if (status === 429) return 'Muitas tentativas. Aguarde alguns instantes e tente novamente.';
    if (status >= 500) return 'Erro interno do servidor. Tente novamente em instantes.';
    return 'Não foi possível concluir a solicitação.';
  }

  async function api(path, options) {
    var opts = options || {};
    var method = (opts.method || 'GET').toUpperCase();
    var headers = {
      'Accept': 'application/json',
      'X-Portal-Request': 'web'
    };
    var fetchOpts = {
      method: method,
      headers: headers,
      credentials: 'same-origin'
    };
    if (opts.body !== undefined) {
      headers['Content-Type'] = 'application/json';
      fetchOpts.body = JSON.stringify(opts.body);
    }
    var res;
    try {
      res = await fetch(path, fetchOpts);
    } catch (err) {
      throw new ApiError('Não foi possível conectar ao servidor. Verifique sua conexão e tente novamente.', 0);
    }
    var text = '';
    try {
      text = await res.text();
    } catch (err) {
      text = '';
    }
    var data = null;
    if (text) {
      try {
        data = JSON.parse(text);
      } catch (err) {
        data = null;
      }
    }
    if (!res.ok) {
      var msg = data && typeof data.error === 'string' && data.error.trim() ? data.error : defaultStatusMessage(res.status);
      throw new ApiError(msg, res.status);
    }
    return data;
  }

  function handleGuardedError(err) {
    if (err && err.status === 401) {
      state.me = null;
      state.sessionLoaded = true;
      toast('Sua sessão expirou. Entre novamente.', 'error');
      if (!location.hash.startsWith('#/entrar')) navigate('#/entrar');
      return true;
    }
    return false;
  }

  function navigate(hash) {
    if (location.hash === hash) {
      renderRoute();
    } else {
      location.hash = hash;
    }
  }

  /* ------------------------------------------------------------------------
     Toasts
     ------------------------------------------------------------------------ */
  function toast(message, type, ms) {
    var container = document.getElementById('toasts');
    if (!container) return;
    var kind = type === 'success' || type === 'error' || type === 'info' ? type : 'info';
    var el = document.createElement('div');
    el.className = 'toast toast-' + kind;
    var iconName = kind === 'success' ? 'check' : kind === 'error' ? 'alert' : 'info';
    el.innerHTML = '<span class="toast-icon">' + icon(iconName, 17) + '</span><span class="toast-text"></span><button type="button" class="toast-close" aria-label="Fechar aviso">' + icon('close', 15) + '</button>';
    el.querySelector('.toast-text').textContent = String(message || '');
    var timer = null;
    function remove() {
      if (!el.isConnected) return;
      if (timer) clearTimeout(timer);
      el.classList.add('leaving');
      setTimeout(function () { if (el.parentNode) el.parentNode.removeChild(el); }, 180);
    }
    el.querySelector('.toast-close').addEventListener('click', remove);
    container.appendChild(el);
    var duration = typeof ms === 'number' ? ms : (kind === 'error' ? 6500 : 4200);    timer = setTimeout(remove, duration);
    return el;
  }

  /* ------------------------------------------------------------------------
     Modal
     ------------------------------------------------------------------------ */
  var modalState = null;

  function openModal(opts) {
    var o = opts || {};
    closeModal();
    var root = document.getElementById('modal-root');
    if (!root) return null;
    var prevFocus = document.activeElement;
    var backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    var dialog = document.createElement('div');
    dialog.className = 'modal' + (o.size ? ' modal-' + o.size : '');
    dialog.setAttribute('role', 'dialog');
    dialog.setAttribute('aria-modal', 'true');
    var titleId = 'modal-title-' + Math.random().toString(36).slice(2, 9);
    dialog.setAttribute('aria-labelledby', titleId);
    dialog.setAttribute('tabindex', '-1');

    var head = document.createElement('div');
    head.className = 'modal-head';
    head.innerHTML = '<h2 class="modal-title" id="' + titleId + '">' + icon(o.iconName || 'sparkles', 18) + '<span class="modal-title-text"></span></h2><button type="button" class="modal-close" aria-label="Fechar">' + icon('close', 18) + '</button>';
    head.querySelector('.modal-title-text').textContent = String(o.title || '');
    var bodyEl = document.createElement('div');
    bodyEl.className = 'modal-body';
    if (o.body instanceof Node) {
      bodyEl.appendChild(o.body);
    } else if (typeof o.body === 'string') {
      bodyEl.innerHTML = o.body;
    }
    var footerEl = document.createElement('div');
    footerEl.className = 'modal-foot';
    if (o.footer instanceof Node) {
      footerEl.appendChild(o.footer);
    } else if (Array.isArray(o.footer)) {
      o.footer.forEach(function (n) { if (n instanceof Node) footerEl.appendChild(n); });
    } else if (typeof o.footer === 'string' && o.footer) {
      footerEl.innerHTML = o.footer;
    }

    dialog.appendChild(head);
    dialog.appendChild(bodyEl);
    dialog.appendChild(footerEl);
    backdrop.appendChild(dialog);
    root.appendChild(backdrop);
    document.body.classList.add('modal-open');

    var ctrl = {
      backdrop: backdrop,
      dialog: dialog,
      bodyEl: bodyEl,
      footerEl: footerEl,
      closed: false,
      close: closeModal,
      setError: function (msg) {
        var existing = bodyEl.querySelector('.modal-error');
        if (!msg) {
          if (existing) existing.remove();
          return;
        }
        if (!existing) {
          existing = document.createElement('div');
          existing.className = 'error-banner modal-error';
          existing.setAttribute('role', 'alert');
          bodyEl.insertBefore(existing, bodyEl.firstChild);
        }
        existing.textContent = msg;
      }
    };

    modalState = {
      ctrl: ctrl,
      prevFocus: prevFocus,
      onClose: typeof o.onClose === 'function' ? o.onClose : null
    };

    head.querySelector('.modal-close').addEventListener('click', closeModal);
    backdrop.addEventListener('mousedown', function (e) {
      if (e.target === backdrop) closeModal();
    });

    requestAnimationFrame(function () {
      if (!modalState || modalState.ctrl !== ctrl) return;
      var target = dialog.querySelector('[autofocus]') ||
        dialog.querySelector('input:not([type="hidden"]):not([disabled]), select:not([disabled]), textarea:not([disabled])') ||
        dialog.querySelector('button:not([disabled])') ||
        dialog;
      try { target.focus(); } catch (e) { /* noop */ }
    });

    return ctrl;
  }

  function closeModal() {
    if (!modalState) return;
    var current = modalState;
    modalState = null;
    if (current.ctrl.backdrop && current.ctrl.backdrop.parentNode) {
      current.ctrl.backdrop.parentNode.removeChild(current.ctrl.backdrop);
    }
    if (!document.getElementById('modal-root') || !document.getElementById('modal-root').childNodes.length) {
      document.body.classList.remove('modal-open');
    }
    current.ctrl.closed = true;
    if (current.prevFocus && current.prevFocus.isConnected && typeof current.prevFocus.focus === 'function') {
      try { current.prevFocus.focus(); } catch (e) { /* noop */ }
    }
    if (current.onClose) {
      try { current.onClose(); } catch (e) { /* noop */ }
    }
  }

  function onGlobalKeydown(e) {
    if (!modalState) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      closeModal();
      return;
    }
    if (e.key === 'Tab') {
      var focusables = modalState.ctrl.dialog.querySelectorAll('a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), [tabindex]:not([tabindex="-1"])');
      if (!focusables.length) {
        e.preventDefault();
        return;
      }
      var first = focusables[0];
      var last = focusables[focusables.length - 1];
      if (e.shiftKey) {
        if (document.activeElement === first || !modalState.ctrl.dialog.contains(document.activeElement)) {
          e.preventDefault();
          last.focus();
        }
      } else if (document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    }
  }

  function confirmDialog(opts) {
    var o = opts || {};
    return new Promise(function (resolve) {
      var settled = false;
      function finish(value) {
        if (settled) return;
        settled = true;
        resolve(value);
      }
      var ctrl = openModal({
        title: o.title || 'Confirmar ação',
        iconName: o.iconName || 'alert',
        size: 'sm',
        onClose: function () { finish(false); }
      });
      if (!ctrl) {
        finish(false);
        return;
      }
      var wrap = document.createElement('div');
      var p = document.createElement('p');
      p.className = 'text-muted mb-0';
      p.style.whiteSpace = 'pre-wrap';
      p.textContent = String(o.message || 'Tem certeza?');
      wrap.appendChild(p);
      ctrl.bodyEl.appendChild(wrap);

      var cancelBtn = document.createElement('button');
      cancelBtn.type = 'button';
      cancelBtn.className = 'btn btn-outline';
      cancelBtn.textContent = o.cancelLabel || 'Cancelar';
      cancelBtn.addEventListener('click', function () { ctrl.close(); });

      var okBtn = document.createElement('button');
      okBtn.type = 'button';
      okBtn.className = 'btn ' + (o.danger === false ? 'btn-primary' : 'btn-danger');
      okBtn.textContent = o.confirmLabel || 'Confirmar';
      okBtn.setAttribute('autofocus', '');
      okBtn.addEventListener('click', function () {
        finish(true);
        ctrl.close();
      });

      ctrl.footerEl.appendChild(cancelBtn);
      ctrl.footerEl.appendChild(okBtn);
    });
  }

  /* ------------------------------------------------------------------------
     Clipboard
     ------------------------------------------------------------------------ */
  async function copyText(text) {
    var value = String(text || '');
    if (!value) return false;
    try {
      if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function' && (window.isSecureContext || location.hostname === 'localhost')) {
        await navigator.clipboard.writeText(value);
        return true;
      }
    } catch (e) { /* fall through to legacy path */ }
    try {
      var ta = document.createElement('textarea');
      ta.value = value;
      ta.setAttribute('readonly', '');
      ta.style.position = 'fixed';
      ta.style.top = '-1000px';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      var ok = false;
      try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
      ta.remove();
      return ok;
    } catch (e) {
      return false;
    }
  }

  function attachCopyButtons(root) {
    var scope = root || document;
    scope.querySelectorAll('[data-copy]').forEach(function (btn) {
      if (btn.dataset.copyBound === '1') return;
      btn.dataset.copyBound = '1';
      btn.addEventListener('click', async function () {
        var value = btn.getAttribute('data-copy') || '';
        var ok = await copyText(value);
        if (ok) {
          btn.classList.add('copied');
          var label = btn.querySelector('[data-copy-label]');
          var previous = label ? label.textContent : '';
          if (label) label.textContent = 'Copiado!';
          toast('Endereço copiado para a área de transferência.', 'success', 2200);
          setTimeout(function () {
            if (!btn.isConnected) return;
            btn.classList.remove('copied');
            if (label) label.textContent = previous || 'Copiar';
          }, 1600);
        } else {
          toast('Não foi possível copiar automaticamente. Selecione o endereço manualmente.', 'error');
        }
      });
    });
  }

  /* ------------------------------------------------------------------------
     Common DOM helpers
     ------------------------------------------------------------------------ */
  function brandHTML(href) {
    return '<a class="brand" href="' + escapeHtml(href) + '">' +
      '<span class="brand-mark">' + icon('sun', 20) + '</span>' +
      '<span class="brand-text"><span>Nascer do Sol</span><small>Minecraft</small></span>' +
      '</a>';
  }

  function userChipHTML(player) {
    var name = player && player.name ? String(player.name) : 'Jogador';
    var initial = name.trim().charAt(0) || '?';
    return '<span class="user-chip" title="' + escapeHtml(name) + '"><span class="avatar" aria-hidden="true">' + escapeHtml(initial) + '</span><span class="user-name">' + escapeHtml(name) + '</span></span>';
  }

  function emptyState(title, description, iconName, actionHtml) {
    return '<div class="empty-state">' +
      '<span class="empty-icon">' + icon(iconName || 'sparkles', 20) + '</span>' +
      '<strong>' + escapeHtml(title) + '</strong>' +
      (description ? '<p>' + escapeHtml(description) + '</p>' : '') +
      (actionHtml ? '<div class="empty-action">' + actionHtml + '</div>' : '') +
      '</div>';
  }

  // Copies each table header into its cells as data-label so the mobile
  // card layout (see styles.css) can name every field without extra markup.
  function labelTables(root) {
    if (!root || typeof root.querySelectorAll !== 'function') return;
    root.querySelectorAll('table.table').forEach(function (tbl) {
      var heads = tbl.querySelectorAll('thead th');
      if (!heads.length) return;
      tbl.querySelectorAll('tbody td').forEach(function (cell) {
        var th = heads[cell.cellIndex];
        var label = th ? th.textContent.trim() : '';
        if (label && !cell.hasAttribute('colspan')) cell.setAttribute('data-label', label);
      });
    });
  }

  function setLoading(container) {
    if (!container) return;
    container.innerHTML =
      '<div class="stat-grid">' +
      '<div class="skeleton skeleton-card"></div>' +
      '<div class="skeleton skeleton-card"></div>' +
      '<div class="skeleton skeleton-card"></div>' +
      '</div>' +
      '<div class="card card-pad">' +
      '<div class="skeleton skeleton-line w-40"></div>' +
      '<div class="skeleton skeleton-line w-80"></div>' +
      '<div class="skeleton skeleton-line w-60"></div>' +
      '<div class="skeleton skeleton-line w-80"></div>' +
      '<div class="skeleton skeleton-line w-40"></div>' +
      '</div>';
  }

  function renderError(container, message, retry, title) {
    if (!container) return;
    container.innerHTML =
      '<div class="error-state" role="alert">' +
      icon('alert', 28) +
      '<strong>' + escapeHtml(title || 'Não foi possível carregar') + '</strong>' +
      '<p>' + escapeHtml(message || 'Erro inesperado.') + '</p>' +
      (typeof retry === 'function' ? '<button type="button" class="btn btn-outline btn-sm" data-retry>' + icon('refresh', 15) + ' Tentar novamente</button>' : '') +
      '</div>';
    if (typeof retry === 'function') {
      var btn = container.querySelector('[data-retry]');
      if (btn) btn.addEventListener('click', retry);
    }
  }

  async function loadTab(ctx, loader, render) {
    var token = ctx.token;
    var contentEl = ctx.contentEl;
    setLoading(contentEl);
    try {
      var data = await loader();
      if (token !== state.renderToken) return;
      if (!contentEl.isConnected) return;
      render(data);
      labelTables(contentEl);
    } catch (err) {
      if (token !== state.renderToken) return;
      if (handleGuardedError(err)) return;
      if (!contentEl.isConnected) return;
      renderError(contentEl, err && err.message ? err.message : 'Erro inesperado.', function () { ctx.reload(); }, err && err.status === 403 ? 'Acesso negado' : 'Não foi possível carregar');
    }
  }

  function setUnreadBadge(count) {
    var n = toNumber(count);
    var value = n && n > 0 ? Math.floor(n) : 0;
    state.unread = value;
    document.querySelectorAll('[data-unread-badge]').forEach(function (el) {
      el.textContent = value > 0 ? formatNumber(value) : '';
      el.classList.toggle('zero', value <= 0);
    });
  }

  /* ------------------------------------------------------------------------
     Landing page
     ------------------------------------------------------------------------ */
  var FALLBACK_FEATURES = [
    { id: 'shop', title: 'Loja entre jogadores', description: 'Anuncie itens em custódia segura, compre, venda e acompanhe pedidos com histórico completo.', tag: 'Economia' },
    { id: 'wallet', title: 'Carteira NDSCoins', description: 'Saldo, extrato detalhado, transferências Pix entre jogadores, bônus de boas-vindas e recompensas diárias.', tag: 'Economia' },
    { id: 'storage', title: 'Baú virtual e backpack', description: 'Sincronize seu inventário em um baú virtual de 36 slots, acessível também pelo backpack craftável.', tag: 'Armazenamento' },
    { id: 'pets', title: 'Pets e habilidades', description: 'Colecione pets com habilidades únicas que acompanham você na jornada.', tag: 'Companheiros' },
    { id: 'hearts', title: 'Corações colecionáveis', description: 'Corações raros concedem vida extra e poderes passivos; cada tipo tem um dono.', tag: 'Progressão' },
    { id: 'professions', title: '15 profissões', description: 'Ganhe XP em ações reais do jogo, suba de nível e desbloqueie habilidades ativas e passivas.', tag: 'Progressão' },
    { id: 'guilds', title: 'Guildas', description: 'Crie ou entre em uma guilda com tag, cor, membros e mural de mensagens.', tag: 'Social' },
    { id: 'dimensions', title: 'Dimensões', description: 'Compre passagens temporárias para o Nether e o End com NDSCoins.', tag: 'Exploração' },
    { id: 'polls', title: 'Enquetes da comunidade', description: 'Participe das decisões do servidor com votações e resultados em tempo real.', tag: 'Comunidade' },
    { id: 'rankings', title: 'Rankings e estatísticas', description: 'Acompanhe os maiores saldos, tempo de jogo, mobs derrotados e blocos minerados.', tag: 'Comunidade' }
  ];

  var FALLBACK_SERVER = {
    name: 'Nascer do Sol',
    tagline: 'Sobrevivência, economia e comunidade em um só lugar.',
    description: 'Um servidor Minecraft Java e Bedrock com menu unificado, economia NDSCoins, profissões, guildas, corações colecionáveis e muito mais.',
    java_address: '190.115.198.238:10073',
    bedrock_address: '190.115.198.238:10074',
    version: 'Java + Bedrock'
  };

  function str(value) {
    return typeof value === 'string' ? value.trim() : '';
  }

  function featureIconName(feature) {
    var key = ((feature && feature.id ? feature.id : '') + ' ' + (feature && feature.title ? feature.title : '') + ' ' + (feature && feature.tag ? feature.tag : '')).toLowerCase();
    if (/loja|shop|mercado|leil/.test(key)) return 'shop';
    if (/carteira|wallet|coin|moeda|pix|economia/.test(key)) return 'wallet';
    if (/ba[uú]|storage|backpack|item|armazen/.test(key)) return 'box';
    if (/pet/.test(key)) return 'paw';
    if (/cora[cç][aã]o|heart/.test(key)) return 'heart';
    if (/profiss/.test(key)) return 'pickaxe';
    if (/guild|cl[aã]/.test(key)) return 'shield';
    if (/dimens|nether|end/.test(key)) return 'compass';
    if (/enquete|poll|vota/.test(key)) return 'poll';
    if (/rank|estat|forbes/.test(key)) return 'trophy';
    if (/changelog|atualiz|novidad/.test(key)) return 'book';
    return 'sparkles';
  }

  var RANK_DEFS = [
    { key: 'wallet', dataKey: 'wallets', label: 'Carteira', icon: 'wallet', format: function (v) { return formatCoins(v); } },
    { key: 'playtime', dataKey: 'playtime', label: 'Tempo de jogo', icon: 'clock', format: function (v) { return escapeHtml(formatDuration(v)); } },
    { key: 'mobs', dataKey: 'mobs', label: 'Mobs', icon: 'sword', format: function (v) { return escapeHtml(formatNumber(v)); } },
    { key: 'blocks', dataKey: 'blocks', label: 'Blocos', icon: 'cube', format: function (v) { return escapeHtml(formatNumber(v)); } }
  ];

  function landingSkeleton() {
    return '<header class="site-header"><div class="container nav-inner">' + brandHTML('#/') +
      '<div class="skeleton skeleton-line" style="width:220px;height:32px;margin:0"></div>' +
      '<div class="skeleton skeleton-line" style="width:150px;height:34px;margin:0"></div>' +
      '</div></header>' +
      '<main class="container" style="padding-top:64px">' +
      '<div class="skeleton skeleton-line w-40" style="height:22px;width:180px"></div>' +
      '<div class="skeleton skeleton-line" style="height:46px;width:62%;margin:18px 0"></div>' +
      '<div class="skeleton skeleton-line w-80" style="height:16px"></div>' +
      '<div class="skeleton skeleton-line w-60" style="height:16px"></div>' +
      '<div class="metrics-grid mt-4">' +
      '<div class="skeleton skeleton-card"></div><div class="skeleton skeleton-card"></div><div class="skeleton skeleton-card"></div><div class="skeleton skeleton-card"></div>' +
      '</div></main>';
  }

  function landingHTML(overview, failed, errorMessage) {
    var ov = overview && typeof overview === 'object' ? overview : {};
    var rawServer = ov.server && typeof ov.server === 'object' ? ov.server : {};
    var fallback = failed || !ov.server;
    var server = {
      name: str(rawServer.name) || FALLBACK_SERVER.name,
      tagline: str(rawServer.tagline) || FALLBACK_SERVER.tagline,
      description: str(rawServer.description) || FALLBACK_SERVER.description,
      java_address: str(rawServer.java_address) || (fallback ? FALLBACK_SERVER.java_address : ''),
      bedrock_address: str(rawServer.bedrock_address) || (fallback ? FALLBACK_SERVER.bedrock_address : ''),
      version: str(rawServer.version) || (fallback ? FALLBACK_SERVER.version : '')
    };

    var metrics = ov.metrics && typeof ov.metrics === 'object' ? ov.metrics : {};
    var features = asArray(ov.features).filter(function (f) { return f && typeof f === 'object'; });
    if (!features.length) features = FALLBACK_FEATURES;

    var rankings = ov.rankings && typeof ov.rankings === 'object' ? ov.rankings : {};
    var changelog = asArray(ov.changelog).filter(function (e) { return e && typeof e === 'object'; });
    var notices = asArray(ov.notices).filter(function (n) { return n && typeof n === 'object'; });

    var me = state.me;
    var panelHref = me ? (me.is_admin ? '#/admin' : '#/portal') : '#/portal';
    var panelLabel = me ? (me.is_admin ? 'Admin' : 'Meu painel') : 'Painel';

    var metricDefs = [
      { key: 'players', label: 'Jogadores', icon: 'users', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'active_players_7d', label: 'Ativos (7 dias)', icon: 'fire', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'wallets_total', label: 'Carteiras', icon: 'wallet', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'sales_volume', label: 'Volume de vendas', icon: 'diamond', fmt: function (v) { return formatCoins(v); } },
      { key: 'sales', label: 'Vendas', icon: 'shop', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'listings', label: 'Anúncios', icon: 'box', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'guilds', label: 'Guildas', icon: 'shield', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'open_polls', label: 'Enquetes abertas', icon: 'poll', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'polls', label: 'Enquetes', icon: 'poll', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'hearts', label: 'Corações', icon: 'heart', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'professions', label: 'Profissões', icon: 'pickaxe', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'pets', label: 'Pets', icon: 'paw', fmt: function (v) { return escapeHtml(formatNumber(v)); } },
      { key: 'changelog', label: 'Atualizações', icon: 'book', fmt: function (v) { return escapeHtml(formatNumber(v)); } }
    ];

    var metricsHtml = metricDefs.map(function (m) {
      return '<div class="metric-card">' +
        '<span class="metric-icon">' + icon(m.icon, 18) + '</span>' +
        '<span class="metric-body"><span class="metric-value">' + m.fmt(metrics[m.key]) + '</span><span class="metric-label">' + escapeHtml(m.label) + '</span></span>' +
        '</div>';
    }).join('');

    var featuresHtml = features.map(function (f) {
      var title = str(f.title) || 'Recurso';
      var desc = str(f.description);
      var tag = str(f.tag);
      var fid = str(f.id) || title;
      return '<article class="feature-card" id="recurso-' + escapeHtml(fid) + '">' +
        '<div class="feature-top"><span class="feature-icon">' + icon(featureIconName(f), 19) + '</span>' +
        (tag ? '<span class="feature-tag">' + escapeHtml(tag) + '</span>' : '') + '</div>' +
        '<h3>' + escapeHtml(title) + '</h3>' +
        (desc ? '<p>' + escapeHtml(desc) + '</p>' : '') +
        '</article>';
    }).join('');

    var rankTabsHtml = RANK_DEFS.map(function (def) {
      return '<button type="button" class="rank-tab' + (def.key === state.activeRank ? ' active' : '') + '" data-rank-tab="' + escapeHtml(def.key) + '" aria-pressed="' + (def.key === state.activeRank ? 'true' : 'false') + '">' + icon(def.icon, 14) + ' ' + escapeHtml(def.label) + '</button>';
    }).join('');

    var changelogHtml = changelog.length ? changelog.slice(0, 6).map(function (e) {
      return '<article class="entry-card">' +
        '<div class="entry-head"><h3 class="entry-title">' + escapeHtml(str(e.title) || 'Atualização') + '</h3>' +
        '<div class="entry-meta">' + icon('clock', 12) + '<span>' + escapeHtml(formatDate(e.created_at)) + '</span>' +
        (str(e.author_name) ? '<span class="dot-sep">•</span><span>' + escapeHtml(str(e.author_name)) + '</span>' : '') + '</div></div>' +
        (str(e.body) ? '<p class="entry-body">' + escapeHtml(str(e.body)) + '</p>' : '') +
        '</article>';
    }).join('') : emptyState(failed ? 'Novidades indisponíveis' : 'Sem novidades ainda', failed ? 'Não foi possível carregar o changelog agora.' : 'As próximas atualizações do servidor aparecerão aqui.', 'book');

    var noticesHtml = notices.length ? notices.slice(0, 6).map(function (n) {
      return '<div class="notice-item">' +
        '<span class="notice-icon">' + icon('megaphone', 15) + '</span>' +
        '<div><div class="notice-text">' + escapeHtml(str(n.text) || '') + '</div>' +
        '<div class="notice-meta">' + escapeHtml(formatDate(n.created_at)) + (str(n.author_name) ? ' • ' + escapeHtml(str(n.author_name)) : '') + '</div></div>' +
        '</div>';
    }).join('') : emptyState(failed ? 'Avisos indisponíveis' : 'Sem avisos no momento', failed ? 'Não foi possível carregar os avisos agora.' : 'Novos avisos da administração aparecerão aqui.', 'megaphone');

    function addressCard(platform, label, address) {
      if (!address) {
        return '<div class="address-card"><div class="address-info"><div class="address-label">' + icon(platform === 'java' ? 'cube' : 'globe', 13) + escapeHtml(label) + '</div><code class="address-value">Indisponível</code></div></div>';
      }
      return '<div class="address-card">' +
        '<div class="address-info"><div class="address-label">' + icon(platform === 'java' ? 'cube' : 'globe', 13) + escapeHtml(label) + '</div>' +
        '<code class="address-value">' + escapeHtml(address) + '</code></div>' +
        '<button type="button" class="copy-btn" data-copy="' + escapeHtml(address) + '" aria-label="Copiar endereço ' + escapeHtml(label) + '">' + icon('copy', 14) + '<span data-copy-label>Copiar</span></button>' +
        '</div>';
    }

    var banner = failed ? '<div class="container mt-2"><div class="warn-banner" role="status">' + icon('info', 17) + '<div class="flex-1">Não foi possível carregar os dados atualizados do servidor' + (errorMessage ? ' (' + escapeHtml(errorMessage) + ')' : '') + '. Exibindo informações básicas do Nascer do Sol. <button type="button" class="btn-link" data-retry-landing>Tentar novamente</button></div></div></div>' : '';

    var panelMini = {
      players: formatNumber(metrics.players),
      guilds: formatNumber(metrics.guilds),
      sales: formatNumber(metrics.sales),
      volume: formatNumber(metrics.sales_volume)
    };

    return '<div class="landing-page">' +
      '<header class="site-header" id="site-header">' +
      '<div class="container nav-inner">' + brandHTML('#/') +
      '<nav class="nav-links" aria-label="Navegação principal">' +
      '<button type="button" class="nav-link-btn" data-scroll="recursos">Recursos</button>' +
      '<button type="button" class="nav-link-btn" data-scroll="rankings">Rankings</button>' +
      '<button type="button" class="nav-link-btn" data-scroll="novidades">Novidades</button>' +
      '<button type="button" class="nav-link-btn" data-scroll="conectar">Como entrar</button>' +
      '</nav>' +
      '<div class="nav-actions">' +
      '<a class="btn btn-ghost btn-sm desktop-only" href="#/entrar">' + icon('key', 15) + ' Entrar</a>' +
      '<a class="btn btn-primary btn-sm desktop-only" href="' + panelHref + '">' + escapeHtml(panelLabel) + '</a>' +
      '<button type="button" class="nav-toggle" id="nav-toggle" aria-label="Abrir menu" aria-expanded="false" aria-controls="mobile-nav">' + icon('menu', 20) + '</button>' +
      '</div></div>' +
      '<div class="mobile-nav" id="mobile-nav">' +
      '<div class="container">' +
      '<button type="button" class="mobile-nav-link" data-scroll="recursos">Recursos</button>' +
      '<button type="button" class="mobile-nav-link" data-scroll="rankings">Rankings</button>' +
      '<button type="button" class="mobile-nav-link" data-scroll="novidades">Novidades</button>' +
      '<button type="button" class="mobile-nav-link" data-scroll="conectar">Como entrar</button>' +
      '<div class="mobile-cta"><a class="btn btn-outline" href="#/entrar">Entrar</a><a class="btn btn-primary" href="' + panelHref + '">' + escapeHtml(panelLabel) + '</a></div>' +
      '</div></div>' +
      '</header>' +

      '<main>' +
      '<section class="hero">' +
      '<div class="container hero-grid">' +
      '<div class="hero-copy">' +
      '<span class="eyebrow"><span class="dot"></span> Servidor Minecraft · Java + Bedrock</span>' +
      '<h1 class="hero-title"><span class="grad">' + escapeHtml(server.name) + '</span></h1>' +
      '<p class="hero-tagline">' + escapeHtml(server.tagline) + '</p>' +
      '<p class="hero-desc">' + escapeHtml(server.description) + '</p>' +
      '<div class="hero-actions">' +
      '<a class="btn btn-primary btn-lg" href="' + panelHref + '">' + icon('arrow-right', 18) + ' Acessar o painel</a>' +
      '<button type="button" class="btn btn-outline btn-lg" data-scroll="conectar">' + icon('compass', 18) + ' Como conectar</button>' +
      '</div>' +
      '<div class="address-grid">' +
      addressCard('java', 'Java Edition', server.java_address) +
      addressCard('bedrock', 'Bedrock Edition', server.bedrock_address) +
      '</div>' +
      '</div>' +
      '<div class="hero-art">' +
      '<div class="hero-sun-card">' +
      (server.version ? '<span class="hero-version">' + escapeHtml(server.version) + '</span>' : '') +
      '<div class="hero-sun">' + icon('sun', 62) + '</div>' +
      '<h2>' + escapeHtml(server.name) + '</h2>' +
      '<p>' + escapeHtml(server.tagline) + '</p>' +
      '<div class="hero-meta"><span class="chip chip-gold">' + icon('users', 13) + ' ' + panelMini.players + ' jogadores</span><span class="chip">' + icon('shield', 13) + ' ' + panelMini.guilds + ' guildas</span></div>' +
      '<div class="hero-stats-mini">' +
      '<div class="hero-stat"><span class="v">' + panelMini.players + '</span><span class="l">Jogadores</span></div>' +
      '<div class="hero-stat"><span class="v">' + panelMini.guilds + '</span><span class="l">Guildas</span></div>' +
      '<div class="hero-stat"><span class="v">' + panelMini.sales + '</span><span class="l">Vendas</span></div>' +
      '<div class="hero-stat"><span class="v">' + panelMini.volume + '</span><span class="l">Volume (NDSCoins)</span></div>' +
      '</div>' +
      '</div></div></div></section>' +

      banner +

      '<section class="metrics-strip" aria-label="Números do servidor">' +
      '<div class="container"><div class="metrics-grid">' + metricsHtml + '</div></div>' +
      '</section>' +

      '<section class="section section-alt" id="recursos">' +
      '<div class="container">' +
      '<div class="section-head"><div class="kicker">Recursos</div><h2 class="section-title">Tudo o que você encontra no servidor</h2><p class="section-sub">Sistemas integrados entre o jogo e o portal, com dados sincronizados em tempo real.</p></div>' +
      '<div class="features-grid">' + featuresHtml + '</div>' +
      '</div></section>' +

      '<section class="section" id="rankings">' +
      '<div class="container">' +
      '<div class="section-head"><div class="kicker">Rankings</div><h2 class="section-title">Destaques da comunidade</h2><p class="section-sub">Os dez primeiros colocados em cada categoria.</p></div>' +
      '<div class="rank-tabs" role="tablist" aria-label="Categorias de ranking">' + rankTabsHtml + '</div>' +
      '<div class="rank-panel" id="rank-panel">' + renderRankPanel(rankings, state.activeRank, failed) + '</div>' +
      '</div></section>' +

      '<section class="section section-alt" id="novidades">' +
      '<div class="container">' +
      '<div class="section-head"><div class="kicker">Novidades</div><h2 class="section-title">Atualizações e avisos</h2><p class="section-sub">Fique por dentro do que mudou no Nascer do Sol.</p></div>' +
      '<div class="grid-2">' +
      '<div class="card card-pad"><div class="card-header"><div><h3 class="card-title">' + icon('book', 17) + ' Changelog</h3><p class="card-sub">Últimas atualizações publicadas</p></div></div><div class="timeline">' + changelogHtml + '</div></div>' +
      '<div class="card card-pad"><div class="card-header"><div><h3 class="card-title">' + icon('megaphone', 17) + ' Avisos</h3><p class="card-sub">Comunicados da administração</p></div></div><div class="notice-list">' + noticesHtml + '</div></div>' +
      '</div></div></section>' +

      '<section class="section" id="conectar">' +
      '<div class="container">' +
      '<div class="section-head"><div class="kicker">Como entrar</div><h2 class="section-title">Conecte-se em poucos passos</h2><p class="section-sub">Disponível para Java Edition e Bedrock Edition via Geyser/Floodgate.</p></div>' +
      '<div class="platform-grid">' +
      '<div class="platform-card">' +
      '<div class="platform-head"><span class="platform-icon">' + icon('cube', 21) + '</span><div><h3>Minecraft Java Edition</h3><p class="platform-sub">' + (server.version ? escapeHtml(server.version) : 'Versão suportada pelo servidor') + '</p></div></div>' +
      addressCard('java', 'Endereço Java', server.java_address) +
      '<ol class="steps">' +
      '<li class="step"><span class="step-num">1</span><span>Abra o Minecraft: Java Edition e vá em <strong>Multijogador → Adicionar servidor</strong>.</span></li>' +
      '<li class="step"><span class="step-num">2</span><span>Cole o endereço <code>' + escapeHtml(server.java_address || 'indisponível') + '</code> e entre no servidor.</span></li>' +
      '<li class="step"><span class="step-num">3</span><span>Dentro do jogo, use <code>/nds</code> para abrir o menu principal.</span></li>' +
      '<li class="step"><span class="step-num">4</span><span>Execute <code>/nds site</code> para gerar seu código de acesso e entrar neste portal.</span></li>' +
      '</ol></div>' +
      '<div class="platform-card">' +
      '<div class="platform-head"><span class="platform-icon">' + icon('globe', 21) + '</span><div><h3>Minecraft Bedrock Edition</h3><p class="platform-sub">Celular, console ou Windows · via Geyser</p></div></div>' +
      addressCard('bedrock', 'Endereço Bedrock', server.bedrock_address) +
      '<ol class="steps">' +
      '<li class="step"><span class="step-num">1</span><span>Abra o Minecraft: Bedrock Edition e vá em <strong>Jogar → Servidores → Adicionar servidor</strong>.</span></li>' +
      '<li class="step"><span class="step-num">2</span><span>Informe o endereço <code>' + escapeHtml(server.bedrock_address || 'indisponível') + '</code> e a porta indicada.</span></li>' +
      '<li class="step"><span class="step-num">3</span><span>Conecte-se: contas Bedrock entram automaticamente via Floodgate.</span></li>' +
      '<li class="step"><span class="step-num">4</span><span>Use <code>/nds</code> no jogo e depois <code>/nds site</code> para acessar o portal.</span></li>' +
      '</ol></div>' +
      '</div>' +
      '</div></section>' +
      '</main>' +

      '<footer class="site-footer">' +
      '<div class="container">' +
      '<div class="footer-grid">' +
      '<div class="footer-brand">' + brandHTML('#/') + '<p>' + escapeHtml(server.description) + '</p></div>' +
      '<div class="footer-links">' +
      '<button type="button" class="footer-link-btn" data-scroll="recursos">Recursos</button>' +
      '<button type="button" class="footer-link-btn" data-scroll="rankings">Rankings</button>' +
      '<button type="button" class="footer-link-btn" data-scroll="novidades">Novidades</button>' +
      '<button type="button" class="footer-link-btn" data-scroll="conectar">Como entrar</button>' +
      '<a href="#/entrar">Entrar</a>' +
      '<a href="' + panelHref + '">' + escapeHtml(panelLabel) + '</a>' +
      '</div></div>' +
      '<div class="footer-bottom"><span>© ' + new Date().getFullYear() + ' Nascer do Sol. Todos os direitos reservados.</span><span>Comunidade Minecraft · não afiliado à Mojang Studios ou Microsoft.</span></div>' +
      '</div></footer>' +
      '</div>';
  }

  function renderRankPanel(rankings, activeKey, failed) {
    var def = null;
    for (var i = 0; i < RANK_DEFS.length; i++) {
      if (RANK_DEFS[i].key === activeKey) { def = RANK_DEFS[i]; break; }
    }
    if (!def) def = RANK_DEFS[0];
    var list = asArray(rankings[def.dataKey || def.key]).filter(function (r) { return r && typeof r === 'object'; });
    if (!list.length) {
      return emptyState(failed ? 'Rankings indisponíveis' : 'Nenhuma pontuação ainda', failed ? 'Não foi possível carregar os rankings agora.' : 'Assim que os jogadores participarem, o ranking aparecerá aqui.', 'trophy');
    }
    var rows = list.slice(0, 10).map(function (entry, index) {
      var pos = toNumber(entry.rank) !== null ? Math.floor(toNumber(entry.rank)) : index + 1;
      var posClass = pos >= 1 && pos <= 3 ? ' rank-' + pos : '';
      var name = str(entry.name) || 'Jogador';
      return '<div class="rank-row' + posClass + '">' +
        '<span class="rank-pos">' + escapeHtml(String(pos)) + '</span>' +
        '<span class="rank-name" title="' + escapeHtml(name) + '">' + escapeHtml(name) + '</span>' +
        '<span class="rank-value">' + def.format(entry.value) + '</span>' +
        '</div>';
    }).join('');
    return '<div class="rank-list">' + rows + '</div>';
  }

  function bindLanding(root, overview, failed) {
    var header = document.getElementById('site-header');
    var toggle = root.querySelector('#nav-toggle');
    var mobileNav = root.querySelector('#mobile-nav');
    if (toggle && mobileNav) {
      toggle.addEventListener('click', function () {
        var open = mobileNav.classList.toggle('open');
        toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
        toggle.innerHTML = icon(open ? 'close' : 'menu', 20);
      });
    }
    root.querySelectorAll('[data-scroll]').forEach(function (btn) {
      btn.addEventListener('click', function (e) {
        e.preventDefault();
        var id = btn.getAttribute('data-scroll');
        var target = id ? document.getElementById(id) : null;
        if (mobileNav && mobileNav.classList.contains('open')) {
          mobileNav.classList.remove('open');
          if (toggle) {
            toggle.setAttribute('aria-expanded', 'false');
            toggle.innerHTML = icon('menu', 20);
          }
        }
        if (target) {
          var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
          target.scrollIntoView({ behavior: reduce ? 'auto' : 'smooth', block: 'start' });
        }
      });
    });
    var retry = root.querySelector('[data-retry-landing]');
    if (retry) retry.addEventListener('click', function () { renderRoute(); });

    var rankTabs = root.querySelector('.rank-tabs');
    var rankPanel = root.querySelector('#rank-panel');
    if (rankTabs && rankPanel) {
      var rankings = overview && overview.rankings && typeof overview.rankings === 'object' ? overview.rankings : {};
      rankTabs.addEventListener('click', function (e) {
        var btn = e.target.closest('[data-rank-tab]');
        if (!btn) return;
        var key = btn.getAttribute('data-rank-tab');
        if (!RANK_DEFS.some(function (d) { return d.key === key; })) return;
        state.activeRank = key;
        rankTabs.querySelectorAll('[data-rank-tab]').forEach(function (b) {
          var active = b === btn;
          b.classList.toggle('active', active);
          b.setAttribute('aria-pressed', active ? 'true' : 'false');
        });
        rankPanel.innerHTML = renderRankPanel(rankings, key, failed);
      });
    }

    attachCopyButtons(root);
  }

  async function renderLanding(token) {
    var app = document.getElementById('app');
    if (!app) return;
    app.innerHTML = landingSkeleton();
    var overview = null;
    var failed = false;
    var errorMessage = '';
    try {
      overview = await api('/api/portal/public/overview');
    } catch (err) {
      failed = true;
      errorMessage = err && err.message ? err.message : 'erro de conexão';
    }
    if (token !== state.renderToken) return;
    app.innerHTML = landingHTML(overview, failed, errorMessage);
    bindLanding(app, overview, failed);
    updateHeaderShadow();
  }

  /* ------------------------------------------------------------------------
     Login page
     ------------------------------------------------------------------------ */
  function loginHeaderHTML() {
    return '<header class="site-header"><div class="container nav-inner">' + brandHTML('#/') +
      '<div class="nav-actions"><a class="btn btn-ghost btn-sm" href="#/">' + icon('arrow-left', 15) + ' Voltar ao início</a></div>' +
      '</div></header>';
  }

  function loginFooterHTML() {
    return '<footer class="site-footer"><div class="container"><div class="footer-bottom" style="margin-top:0;border-top:0;padding-top:0"><span>© ' + new Date().getFullYear() + ' Nascer do Sol.</span><a href="#/">Início</a></div></div></footer>';
  }

  function loginPageHTML() {
    var connected = state.me;
    var side =
      '<div class="auth-side">' +
      '<span class="eyebrow"><span class="dot"></span> Portal do jogador</span>' +
      '<h1>Entre no <span class="text-gold">Nascer do Sol</span></h1>' +
      '<p>Use o código gerado dentro do jogo para acessar sua carteira, loja, itens, pets, enquetes e muito mais.</p>' +
      '<div class="auth-steps">' +
      '<div class="auth-step"><span class="step-num">1</span><div><strong>Entre no servidor</strong><span>Conecte-se pelo Java ou Bedrock usando os endereços da página inicial.</span></div></div>' +
      '<div class="auth-step"><span class="step-num">2</span><div><strong>Gere seu código</strong><span>Execute <code>/nds site</code> no jogo. Administradores também podem usar <code>/ndsa site</code>.</span></div></div>' +
      '<div class="auth-step"><span class="step-num">3</span><div><strong>Acesse o portal</strong><span>Informe seu nick e o código de 8 caracteres. Cada código vale por 10 minutos e só pode ser usado uma vez.</span></div></div>' +
      '</div>' +
      '</div>';

    var gameCard;
    if (connected) {
      var playerName = connected.name ? String(connected.name) : 'Jogador';
      gameCard =
        '<div class="auth-card glow">' +
        '<div class="auth-card-head"><span class="head-icon">' + icon('user', 18) + '</span><h2>Você já está conectado</h2></div>' +
        '<p class="auth-desc">Sessão ativa como <strong>' + escapeHtml(playerName) + '</strong>' + (connected.is_admin ? ' ' + badge('Administrador', 'gold') : '') + '.</p>' +
        '<div class="auth-connected">' +
        '<a class="btn btn-primary" href="' + (connected.is_admin ? '#/admin' : '#/portal') + '">' + icon('arrow-right', 17) + (connected.is_admin ? ' Abrir painel administrativo' : ' Abrir meu portal') + '</a>' +
        '<a class="btn btn-outline" href="#/portal">' + icon('user', 16) + ' Portal do jogador</a>' +
        '<button type="button" class="btn btn-ghost" data-logout>' + icon('logout', 16) + ' Sair desta conta</button>' +
        '</div></div>';
    } else {
      gameCard =
        '<div class="auth-card glow">' +
        '<div class="auth-card-head"><span class="head-icon">' + icon('key', 18) + '</span><h2>Código do jogo</h2></div>' +
        '<p class="auth-desc">Informe o nick que você usa no servidor e o código de acesso gerado no jogo.</p>' +
        '<div id="login-error-slot"></div>' +
        '<div class="code-help">' + icon('info', 15) + '<div>No jogo, execute <code>/nds site</code> (ou <code>/ndsa site</code> se for admin). O código tem 8 caracteres e expira em 10 minutos.</div></div>' +
        '<form id="login-form" novalidate>' +
        '<div class="field"><label class="label" for="login-name">Nick no servidor <span class="req">*</span></label>' +
        '<input class="input" id="login-name" name="name" type="text" autocomplete="username" maxlength="32" placeholder="Ex.: Steve" required spellcheck="false" autofocus></div>' +
        '<div class="field"><label class="label" for="login-code">Código de acesso <span class="req">*</span></label>' +
        '<input class="input input-code" id="login-code" name="code" type="text" inputmode="text" autocomplete="one-time-code" maxlength="8" placeholder="ABCD2345" required spellcheck="false" autocapitalize="characters"></div>' +
        '<div class="form-actions"><button type="submit" class="btn btn-primary btn-lg full-width" id="login-submit">' + icon('key', 18) + ' Entrar no portal</button></div>' +
        '</form></div>';
    }

    return '<div class="auth-page">' +
      loginHeaderHTML() +
      '<main class="auth-main"><div class="container">' +
      '<div class="auth-grid">' + side +
      '<div class="auth-panel">' + gameCard +
      (connected ? '' : '<div id="dev-slot"></div>') +
      '</div></div></div></main>' +
      loginFooterHTML() +
      '</div>';
  }

  function showLoginError(slot, message) {
    if (!slot) return;
    if (!message) {
      slot.innerHTML = '';
      return;
    }
    slot.innerHTML = '<div class="error-banner" role="alert">' + icon('alert', 16) + '<span>' + escapeHtml(message) + '</span></div>';
  }

  function afterLoginSuccess(player) {
    state.me = player;
    state.sessionLoaded = true;
    state.unread = 0;
    toast('Bem-vindo(a), ' + (player.name || 'jogador') + '!', 'success');
    navigate(player.is_admin ? '#/admin' : '#/portal');
  }

  async function fetchDevAccounts() {
    try {
      var res = await fetch('/api/portal/auth/dev/accounts', {
        method: 'GET',
        headers: { 'Accept': 'application/json', 'X-Portal-Request': 'web' },
        credentials: 'same-origin'
      });
      if (res.status !== 200) return null;
      var data = null;
      try { data = await res.json(); } catch (e) { data = null; }
      if (!data || !Array.isArray(data.accounts)) return null;
      return data.accounts.filter(function (a) { return a && typeof a === 'object' && typeof a.uuid === 'string' && a.uuid; });
    } catch (err) {
      return null;
    }
  }

  function devAccountsHTML(accounts) {
    var buttons = accounts.map(function (acc) {
      var name = str(acc.name) || 'Jogador';
      var label = str(acc.label);
      return '<button type="button" class="dev-account" data-dev-uuid="' + escapeHtml(acc.uuid) + '" data-dev-name="' + escapeHtml(name) + '">' +
        '<span style="min-width:0"><span class="dev-name">' + escapeHtml(name) + '</span>' +
        (label && label !== name ? '<span class="dev-label">' + escapeHtml(label) + '</span>' : '') + '</span>' +
        (acc.is_admin ? badge('Admin', 'gold') : '') +
        '</button>';
    }).join('');
    return '<div class="auth-card dev-card" id="dev-card">' +
      '<div class="auth-card-head"><span class="head-icon">' + icon('sparkles', 18) + '</span><h2>Acesso dev</h2>' + badge('Somente desenvolvimento', 'warn') + '</div>' +
      '<p class="auth-desc">Login direto sem código, disponível apenas neste ambiente de desenvolvimento. Selecione uma conta para entrar.</p>' +
      '<div id="dev-error-slot"></div>' +
      '<div class="dev-list">' + buttons + '</div>' +
      '</div>';
  }

  async function renderLogin(token, route) {
    var app = document.getElementById('app');
    if (!app) return;
    app.innerHTML = loginPageHTML();

    var linkCode = route && route.code ? String(route.code) : '';
    var linkNick = route && route.nick ? String(route.nick) : '';

    var logoutBtn = app.querySelector('[data-logout]');
    if (logoutBtn) {
      logoutBtn.addEventListener('click', function () { performLogout(logoutBtn); });
    }

    var form = app.querySelector('#login-form');
    if (form) {
      var nameInput = app.querySelector('#login-name');
      var codeInput = app.querySelector('#login-code');
      var submitBtn = app.querySelector('#login-submit');
      var errorSlot = app.querySelector('#login-error-slot');
      var submitDefault = submitBtn ? submitBtn.innerHTML : '';

      codeInput.addEventListener('input', function () {
        var cleaned = codeInput.value.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 8);
        if (codeInput.value !== cleaned) codeInput.value = cleaned;
      });

      async function submitLogin() {
        showLoginError(errorSlot, '');
        var name = nameInput.value.trim();
        var code = codeInput.value.trim().toUpperCase();
        if (!name) {
          showLoginError(errorSlot, 'Informe seu nick no servidor.');
          nameInput.focus();
          return;
        }
        if (name.length > 32) {
          showLoginError(errorSlot, 'O nick deve ter no máximo 32 caracteres.');
          nameInput.focus();
          return;
        }
        if (!/^[A-Z0-9]{8}$/.test(code)) {
          showLoginError(errorSlot, 'O código deve ter exatamente 8 caracteres (letras e números).');
          codeInput.focus();
          return;
        }
        setButtonBusy(submitBtn, true, 'Entrando...', submitDefault);
        try {
          var data = await api('/api/portal/auth/link', { method: 'POST', body: { name: name, code: code } });
          var player = data && data.player;
          if (!player || !player.uuid) throw new ApiError('Resposta inesperada do servidor ao entrar.', 500);
          if (token !== state.renderToken) return;
          afterLoginSuccess(player);
        } catch (err) {
          if (token !== state.renderToken) return;
          var msg = err && err.message ? err.message : 'Não foi possível entrar.';
          showLoginError(errorSlot, msg);
          if (submitBtn) setButtonBusy(submitBtn, false, '', submitDefault);
        }
      }

      form.addEventListener('submit', function (e) {
        e.preventDefault();
        submitLogin();
      });

      // One-click link: fill both fields from the URL and log in without a
      // keystroke. The code is stripped from the address bar right away so a
      // refresh, a bookmark or a shared screenshot cannot replay it.
      if (linkCode) {
        if (linkNick) nameInput.value = linkNick;
        codeInput.value = linkCode;
        try { history.replaceState(null, '', '#/entrar'); } catch (err) { /* noop */ }
        if (linkNick) {
          submitLogin();
        } else {
          nameInput.focus();
        }
      }
    }

    if (!state.me) {
      var accounts = await fetchDevAccounts();
      if (token !== state.renderToken) return;
      var slot = app.querySelector('#dev-slot');
      if (slot && accounts && accounts.length) {
        slot.innerHTML = devAccountsHTML(accounts);
        var card = app.querySelector('#dev-card');
        var devErrorSlot = app.querySelector('#dev-error-slot');
        if (card) {
          card.addEventListener('click', async function (e) {
            var btn = e.target.closest('[data-dev-uuid]');
            if (!btn) return;
            var uuid = btn.getAttribute('data-dev-uuid');
            var devName = btn.getAttribute('data-dev-name') || 'jogador';
            if (!uuid) return;
            showLoginError(devErrorSlot, '');
            var all = card.querySelectorAll('.dev-account');
            all.forEach(function (b) { b.disabled = true; });
            try {
              var data = await api('/api/portal/auth/dev', { method: 'POST', body: { uuid: uuid } });
              var player = data && data.player;
              if (!player || !player.uuid) throw new ApiError('Resposta inesperada do servidor ao entrar.', 500);
              if (token !== state.renderToken) return;
              afterLoginSuccess(player);
            } catch (err) {
              if (token !== state.renderToken) return;
              all.forEach(function (b) { b.disabled = false; });
              showLoginError(devErrorSlot, (err && err.message) || 'Não foi possível entrar com a conta dev.');
              if (devName && err && err.status === 404) {
                showLoginError(devErrorSlot, 'O acesso dev foi desativado neste ambiente.');
              }
            }
          });
        }
      }
    }
  }

  function setButtonBusy(btn, busy, label, defaultHTML) {
    if (!btn) return;
    if (busy) {
      btn.disabled = true;
      btn.classList.add('is-busy');
      btn.dataset.defaultHtml = defaultHTML || btn.innerHTML;
      btn.innerHTML = '<span class="spin" aria-hidden="true"></span> ' + escapeHtml(label || 'Aguarde...');
    } else {
      btn.disabled = false;
      btn.classList.remove('is-busy');
      btn.innerHTML = btn.dataset.defaultHtml || defaultHTML || btn.innerHTML;
    }
  }

  /* ------------------------------------------------------------------------
     Logout
     ------------------------------------------------------------------------ */
  async function performLogout(btn) {
    var defaultHTML = btn ? btn.innerHTML : '';
    setButtonBusy(btn, true, 'Saindo...', defaultHTML);
    try {
      await api('/api/portal/auth/logout', { method: 'POST' });
      state.me = null;
      state.sessionLoaded = true;
      state.unread = 0;
      toast('Você saiu da sua conta.', 'info');
      navigate('#/');
    } catch (err) {
      if (btn) setButtonBusy(btn, false, '', defaultHTML);
      toast((err && err.message) || 'Não foi possível sair.', 'error');
    }
  }

  /* ------------------------------------------------------------------------
     Session guard
     ------------------------------------------------------------------------ */
  async function ensureSession() {
    if (state.sessionLoaded && state.me) return state.me;
    try {
      var data = await api('/api/portal/me');
      if (data && data.player && data.player.uuid) {
        state.me = data.player;
        state.sessionLoaded = true;
        return state.me;
      }
      throw new ApiError('Sessão inválida. Entre novamente.', 401);
    } catch (err) {
      if (err && err.status === 401) {
        state.me = null;
        state.sessionLoaded = true;
        toast('Entre para acessar o painel.', 'info');
        navigate('#/entrar');
        return null;
      }
      throw err;
    }
  }

  /* ------------------------------------------------------------------------
     Workspace shell (portal + admin)
     ------------------------------------------------------------------------ */
  function shellLoading(message) {
    return '<div class="boot-screen" role="status"><div class="spinner" aria-hidden="true"></div><p class="boot-sub">' + escapeHtml(message || 'Carregando…') + '</p></div>';
  }

  function shellErrorHTML(message) {
    return '<div class="workspace-page"><main class="container" style="padding-top:64px"><div class="error-state" role="alert">' +
      icon('alert', 28) + '<strong>Não foi possível carregar o painel</strong><p>' + escapeHtml(message || 'Erro de conexão.') + '</p>' +
      '<button type="button" class="btn btn-outline btn-sm" data-shell-retry>' + icon('refresh', 15) + ' Tentar novamente</button>' +
      '<a class="btn btn-ghost btn-sm" href="#/">Voltar ao início</a></div></main></div>';
  }

  function shellHTML(opts) {
    var kind = opts.kind;
    var isAdmin = kind === 'admin';
    var tabs = isAdmin ? ADMIN_TABS : PORTAL_TABS;
    var activeTab = opts.activeTab;
    var basePath = isAdmin ? '#/admin' : '#/portal';
    var player = opts.player;
    var meta = null;
    for (var i = 0; i < tabs.length; i++) {
      if (tabs[i].id === activeTab) { meta = tabs[i]; break; }
    }
    if (!meta) meta = tabs[0];

    var links = isAdmin
      ? '<a href="#/admin" class="active">' + icon('dashboard', 15) + ' Admin</a><a href="#/portal">' + icon('user', 15) + ' Portal</a>'
      : '<a href="#/">' + icon('home', 15) + ' Início</a>' + (player.is_admin ? '<a href="#/admin">' + icon('shield', 15) + ' Admin</a>' : '');

    var navLinks = tabs.map(function (t) {
      var active = t.id === activeTab;
      var badgeHtml = '';
      if (!isAdmin && t.id === 'inbox') {
        var unreadNow = toNumber(state.unread) || 0;
        badgeHtml = '<span class="side-badge' + (unreadNow > 0 ? '' : ' zero') + '" data-unread-badge>' + (unreadNow > 0 ? escapeHtml(formatNumber(unreadNow)) : '') + '</span>';
      }
      return '<a class="side-link' + (active ? ' active' : '') + '" href="' + basePath + '/' + escapeHtml(t.id) + '"' + (active ? ' aria-current="page"' : '') + '>' +
        icon(t.icon, 17) + '<span class="side-label">' + escapeHtml(t.label) + '</span>' + badgeHtml + '</a>';
    }).join('');

    return '<div class="workspace-page">' +
      '<header class="appbar"><div class="container nav-inner">' +
      brandHTML('#/') +
      '<nav class="appbar-links" aria-label="Navegação">' + links + '</nav>' +
      '<div class="user-area" style="margin-left:auto">' +
      (isAdmin ? badge('Admin', 'gold') : '') +
      userChipHTML(player) +
      '<button type="button" class="btn btn-ghost btn-sm" data-logout title="Sair" aria-label="Sair">' + icon('logout', 16) + '<span class="logout-text">Sair</span></button>' +
      '</div></div></header>' +
      '<div class="workspace">' +
      '<aside class="sidebar">' +
      '<div class="sidebar-title">' + (isAdmin ? 'Painel administrativo' : 'Portal do jogador') + '</div>' +
      '<nav class="side-nav" aria-label="Seções do painel">' + navLinks + '</nav>' +
      '<div class="sidebar-note"><strong>' + (isAdmin ? 'Auditoria ativa' : 'Acesso seguro') + '</strong>' +
      (isAdmin ? 'Todas as alterações administrativas são registradas na auditoria.' : 'Sua sessão usa cookie seguro. Gere novos códigos no jogo com /nds site.') +
      '</div>' +
      '</aside>' +
      '<main class="main-panel" id="main-panel">' +
      '<div class="tab-head"><div><h1 class="tab-title">' + escapeHtml(meta.label) + '</h1><p class="tab-sub">' + escapeHtml(meta.subtitle || '') + '</p></div>' +
      (isAdmin ? '<span class="badge badge-gold">' + icon('shield', 12) + ' Administrador</span>' : '') +
      '</div>' +
      '<div id="tab-content" class="tab-content"></div>' +
      '</main>' +
      '</div>' +
      '</div>';
  }

  function bindShell(root) {
    var logoutBtn = root.querySelector('[data-logout]');
    if (logoutBtn) {
      logoutBtn.addEventListener('click', function () { performLogout(logoutBtn); });
    }
  }

  function renderForbidden(player) {
    var app = document.getElementById('app');
    app.innerHTML = '<div class="workspace-page">' +
      '<header class="appbar"><div class="container nav-inner">' + brandHTML('#/') +
      '<div class="user-area" style="margin-left:auto">' + userChipHTML(player) +
      '<button type="button" class="btn btn-ghost btn-sm" data-logout>' + icon('logout', 16) + '<span class="logout-text">Sair</span></button></div>' +
      '</div></header>' +
      '<main class="container"><div class="page-403 card">' +
      '<div class="big-icon">' + icon('lock', 28) + '</div>' +
      '<h1>Acesso restrito</h1>' +
      '<p>Esta área é exclusiva para administradores do Nascer do Sol. Sua conta não tem permissão de administrador.</p>' +
      '<div class="row-wrap" style="justify-content:center">' +
      '<a class="btn btn-primary" href="#/portal">' + icon('user', 16) + ' Ir para o portal do jogador</a>' +
      '<a class="btn btn-outline" href="#/">' + icon('home', 16) + ' Voltar ao início</a>' +
      '</div></div></main></div>';
    bindShell(app);
  }

  function loadPortalTab(token, tabId, player, contentEl) {
    var loader = NDS.portalLoaders[tabId] || NDS.portalLoaders.overview;
    if (typeof loader !== 'function') {
      setLoading(contentEl);
      return;
    }
    var ctx = {
      token: token,
      tabId: tabId,
      player: player,
      contentEl: contentEl,
      reload: function () {
        if (token !== state.renderToken) return;
        loadPortalTab(token, tabId, player, contentEl);
      }
    };
    return loader(ctx);
  }

  function loadAdminTab(token, tabId, player, contentEl) {
    var loader = NDS.adminLoaders[tabId] || NDS.adminLoaders.overview;
    if (typeof loader !== 'function') {
      setLoading(contentEl);
      return;
    }
    var ctx = {
      token: token,
      tabId: tabId,
      player: player,
      contentEl: contentEl,
      reload: function () {
        if (token !== state.renderToken) return;
        loadAdminTab(token, tabId, player, contentEl);
      }
    };
    return loader(ctx);
  }

  async function renderPortal(token, tab) {
    var app = document.getElementById('app');
    if (!app) return;
    app.innerHTML = shellLoading('Carregando portal do jogador…');
    var player;
    try {
      player = await ensureSession();
    } catch (err) {
      if (token !== state.renderToken) return;
      app.innerHTML = shellErrorHTML(err && err.message);
      var retry = app.querySelector('[data-shell-retry]');
      if (retry) retry.addEventListener('click', function () { renderRoute(); });
      return;
    }
    if (token !== state.renderToken) return;
    if (!player) return;
    app.innerHTML = shellHTML({ kind: 'portal', player: player, activeTab: tab });
    document.title = 'Portal do jogador — Nascer do Sol';
    bindShell(app);
    var contentEl = document.getElementById('tab-content');
    if (contentEl) loadPortalTab(token, tab, player, contentEl);
  }

  async function renderAdmin(token, tab) {
    var app = document.getElementById('app');
    if (!app) return;
    app.innerHTML = shellLoading('Carregando painel administrativo…');
    var player;
    try {
      player = await ensureSession();
    } catch (err) {
      if (token !== state.renderToken) return;
      app.innerHTML = shellErrorHTML(err && err.message);
      var retry = app.querySelector('[data-shell-retry]');
      if (retry) retry.addEventListener('click', function () { renderRoute(); });
      return;
    }
    if (token !== state.renderToken) return;
    if (!player) return;
    if (!player.is_admin) {
      renderForbidden(player);
      document.title = 'Acesso restrito — Nascer do Sol';
      return;
    }
    app.innerHTML = shellHTML({ kind: 'admin', player: player, activeTab: tab });
    document.title = 'Painel administrativo — Nascer do Sol';
    bindShell(app);
    var contentEl = document.getElementById('tab-content');
    if (contentEl) loadAdminTab(token, tab, player, contentEl);
  }

  /* ------------------------------------------------------------------------
     Router
     ------------------------------------------------------------------------ */
  function decodeSegment(seg) {
    try {
      return decodeURIComponent(seg);
    } catch (e) {
      return seg;
    }
  }

  function parseHash() {
    var raw = location.hash || '';
    var path = raw.charAt(0) === '#' ? raw.slice(1) : raw;
    var clean = path.split('?')[0].replace(/\/+$/, '');
    if (!clean || clean === '/') return { name: 'landing' };
    var parts = clean.split('/').filter(Boolean).map(decodeSegment);
    if (parts.length === 1 && parts[0] === 'entrar') return { name: 'login' };
    // One-click link: `#/entrar/<code>/<nick>` logs in on load. The fragment
    // never reaches the server, so the code stays out of the access logs.
    if (parts[0] === 'entrar') {
      return { name: 'login', code: (parts[1] || '').toUpperCase(), nick: parts[2] || '' };
    }
    if (parts[0] === 'portal') {
      var ptab = parts[1] || 'overview';
      if (!PORTAL_TABS.some(function (t) { return t.id === ptab; })) ptab = 'overview';
      return { name: 'portal', tab: ptab };
    }
    if (parts[0] === 'admin') {
      var atab = parts[1] || 'overview';
      if (!ADMIN_TABS.some(function (t) { return t.id === atab; })) atab = 'overview';
      return { name: 'admin', tab: atab };
    }
    return { name: 'unknown' };
  }

  function updateHeaderShadow() {
    var header = document.getElementById('site-header');
    if (header) header.classList.toggle('scrolled', window.scrollY > 8);
  }

  function renderRoute() {
    closeModal();
    closeMobileNav();
    var route = parseHash();
    if (route.name === 'unknown') {
      try { history.replaceState(null, '', '#/'); } catch (e) { location.hash = '#/'; }
      route = { name: 'landing' };
    }
    var token = ++state.renderToken;
    try {
      window.scrollTo(0, 0);
    } catch (e) { /* noop */ }

    if (route.name === 'landing') {
      document.title = 'Nascer do Sol — Servidor Minecraft Java e Bedrock';
      renderLanding(token);
    } else if (route.name === 'login') {
      document.title = 'Entrar — Nascer do Sol';
      renderLogin(token, route);
    } else if (route.name === 'portal') {
      document.title = 'Portal do jogador — Nascer do Sol';
      renderPortal(token, route.tab);
    } else if (route.name === 'admin') {
      document.title = 'Painel administrativo — Nascer do Sol';
      renderAdmin(token, route.tab);
    }
  }

  function closeMobileNav() {
    var nav = document.getElementById('mobile-nav');
    if (nav && nav.classList.contains('open')) {
      nav.classList.remove('open');
      var toggle = document.getElementById('nav-toggle');
      if (toggle) {
        toggle.setAttribute('aria-expanded', 'false');
        toggle.innerHTML = icon('menu', 20);
      }
    }
  }

  async function init() {
    document.addEventListener('keydown', onGlobalKeydown);
    window.addEventListener('hashchange', renderRoute);
    window.addEventListener('scroll', updateHeaderShadow, { passive: true });
    window.setInterval(updateCountdowns, 1000);
    renderRoute();
  }

  /* ------------------------------------------------------------------------
     Exports used by portal.js / admin.js
     ------------------------------------------------------------------------ */
  NDS.setButtonBusy = setButtonBusy;
  NDS.formatRemaining = formatRemaining;
  NDS.updateCountdowns = updateCountdowns;
  NDS.labelTables = labelTables;
  NDS.formatDateTimeInput = function (value) {
    var d = parseDate(value);
    if (!d) return '';
    var pad = function (n) { return String(n).padStart(2, '0'); };
    return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + 'T' + pad(d.getHours()) + ':' + pad(d.getMinutes());
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
