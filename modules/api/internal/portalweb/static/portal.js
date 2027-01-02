/* ==========================================================================
   Nascer do Sol — Portal do jogador (tabs & actions)
   ========================================================================== */
(function () {
  'use strict';

  var NDS = window.NDS;
  if (!NDS) return;

  var esc = NDS.esc;
  var icon = NDS.icon;
  var api = NDS.api;
  var toast = NDS.toast;
  var loadTab = NDS.loadTab;
  var formatNumber = NDS.formatNumber;
  var formatCoins = NDS.formatCoins;
  var formatCoinsPlain = NDS.formatCoinsPlain;
  var formatDuration = NDS.formatDuration;
  var formatDistanceCm = NDS.formatDistanceCm;
  var formatDate = NDS.formatDate;
  var formatYmd = NDS.formatYmd;
  var formatRelative = NDS.formatRelative;
  var humanize = NDS.humanize;
  var professionLabel = NDS.professionLabel;
  var dimensionLabel = NDS.dimensionLabel;
  var priceModeLabel = NDS.priceModeLabel;
  var badge = NDS.badge;
  var emptyState = NDS.emptyState;
  var toNumber = NDS.toNumber;
  var asArray = NDS.asArray;

  /* ---------- shared bits ---------- */

  function sectionCard(title, iconName, bodyHtml, opts) {
    var o = opts || {};
    var countHtml = typeof o.count === 'number' || typeof o.count === 'string'
      ? '<span class="count">' + esc(String(o.count)) + '</span>' : '';
    var extra = o.extra || '';
    return '<section class="section-card">' +
      '<div class="section-card-head"><div class="section-card-title">' + icon(iconName || 'sparkles', 17) + esc(title) + countHtml + '</div>' + extra + '</div>' +
      bodyHtml +
      '</section>';
  }

  function tableWrap(tableHtml, compact) {
    return '<div class="table-wrap"><table class="table' + (compact ? ' compact' : '') + '">' + tableHtml + '</table></div>';
  }

  function itemAvatar(material, itemName) {
    var src = String(material || itemName || '?').replace(/[^A-Za-z0-9]/g, '');
    var label = src.slice(0, 2) || '?';
    return '<span class="item-avatar" aria-hidden="true">' + esc(label) + '</span>';
  }

  function itemCell(itemName, material, extra) {
    var name = itemName && String(itemName).trim() ? String(itemName) : (material && String(material).trim() ? humanize(String(material).replace(/_/g, ' ').toLowerCase()) : '—');
    var mat = material && String(material).trim() ? String(material) : '';
    return '<div class="item-cell">' + itemAvatar(material, itemName) +
      '<div><span class="item-name">' + esc(name) + '</span>' +
      (mat ? '<span class="item-mat">' + esc(mat) + '</span>' : '') +
      (extra ? '<span class="cell-sub">' + extra + '</span>' : '') +
      '</div></div>';
  }

  function statusOrDash(value) {
    return value === null || value === undefined || value === '' ? '—' : esc(String(value));
  }

  function roleLabel(role) {
    var map = { owner: 'Dono', leader: 'Líder', officer: 'Oficial', member: 'Membro' };
    var key = String(role || '').toLowerCase();
    return map[key] || humanize(role);
  }

  function statusLabel(value) {
    var map = {
      active: 'Ativa', expired: 'Expirada', ended: 'Encerrada', cancelled: 'Cancelada', canceled: 'Cancelada',
      pending: 'Pendente', completed: 'Concluída', complete: 'Concluída', done: 'Concluída',
      delivered: 'Entregue', approved: 'Aprovada', rejected: 'Rejeitada', refunded: 'Estornada',
      open: 'Aberto', closed: 'Fechado', paid: 'Pago', owned: 'Adquirido', failed: 'Falhou', refunding: 'Estornando'
    };
    var key = String(value || '').toLowerCase();
    return map[key] || humanize(value);
  }

  function statusTone(value) {
    var key = String(value || '').toLowerCase();
    if (/active|completed|complete|done|delivered|approved|paid|open|owned/.test(key)) return 'ok';
    if (/pending|refunding/.test(key)) return 'warn';
    if (/expired|ended|cancelled|canceled|rejected|failed|refunded/.test(key)) return 'muted';
    if (/closed/.test(key)) return 'info';
    return 'muted';
  }

  var LEDGER_KINDS = {
    welcome: 'Boas-vindas', daily: 'Diária', mission: 'Missão', sale: 'Venda', purchase: 'Compra',
    refund: 'Estorno', pix_in: 'Pix recebido', pix_out: 'Pix enviado', pix: 'Pix', admin: 'Ajuste admin',
    tax: 'Taxa', shelf: 'Banca', order: 'Pedido', transfer: 'Transferência'
  };

  function ledgerKindLabel(kind) {
    var key = String(kind || '').toLowerCase();
    return LEDGER_KINDS[key] || humanize(kind);
  }

  function ledgerTone(kind) {
    var key = String(kind || '').toLowerCase();
    if (/welcome|daily|mission|sale|pix_in|refund|admin/.test(key)) return 'gold';
    if (/purchase|pix_out|tax/.test(key)) return 'info';
    return 'muted';
  }

  var INBOX_KINDS = {
    sale: 'Venda', purchase: 'Compra', poll: 'Enquete', guild: 'Guilda', notice: 'Aviso',
    heart: 'Coração', hearts: 'Coração', profession: 'Profissão', professions: 'Profissão',
    dimension: 'Dimensão', dimensions: 'Dimensão', mission: 'Missão', order: 'Pedido',
    shop: 'Loja', pix: 'Pix', wallet: 'Carteira', admin: 'Administração'
  };

  function inboxKindLabel(kind) {
    var key = String(kind || '').toLowerCase();
    return INBOX_KINDS[key] || humanize(kind);
  }

  function infoBanner(text, iconName) {
    return '<div class="info-banner">' + icon(iconName || 'info', 16) + '<div class="flex-1">' + esc(text) + '</div></div>';
  }

  function warnBanner(text, iconName) {
    return '<div class="warn-banner">' + icon(iconName || 'alert', 16) + '<div class="flex-1">' + esc(text) + '</div></div>';
  }

  function copyUuidButton(uuid) {
    if (!uuid) return '';
    return '<button type="button" class="copy-inline" data-copy="' + esc(uuid) + '" title="Copiar UUID" aria-label="Copiar UUID">' + icon('copy', 13) + '</button>';
  }

  function linkButton(href, label, iconName, cls) {
    return '<a class="btn ' + (cls || 'btn-outline') + ' btn-sm" href="' + esc(href) + '">' + icon(iconName || 'arrow-right', 15) + ' ' + esc(label) + '</a>';
  }

  /* ---------- overview ---------- */

  NDS.portalLoaders.overview = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/profile');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var player = d.player && typeof d.player === 'object' ? d.player : ctx.player;
      var wallet = d.wallet && typeof d.wallet === 'object' ? d.wallet : {};
      var stats = d.stats && typeof d.stats === 'object' ? d.stats : {};
      var ranks = d.ranks && typeof d.ranks === 'object' ? d.ranks : {};
      var professions = asArray(d.professions);
      var hearts = asArray(d.hearts);
      var guild = d.guild && typeof d.guild === 'object' ? d.guild : null;
      var dims = d.dimensions && typeof d.dimensions === 'object' ? d.dimensions : {};
      var activeDims = asArray(dims.active).filter(function (a) { return a && typeof a === 'object'; });
      var unread = toNumber(d.unread_inbox);
      unread = unread && unread > 0 ? Math.floor(unread) : 0;
      if (NDS.state && typeof NDS.setUnreadBadge === 'function') NDS.setUnreadBadge(unread);

      var walletRank = toNumber(wallet.rank);
      var balance = wallet.balance;
      var rankDisplay = function (v) {
        var n = toNumber(v);
        return n && n > 0 ? '#' + formatNumber(Math.floor(n)) : '—';
      };

      var statCards =
        '<div class="stat-grid">' +
        '<div class="stat-card highlight"><div class="stat-top"><span class="stat-label">Saldo</span><span class="stat-icon">' + icon('wallet', 17) + '</span></div>' +
        '<div class="stat-value">' + formatCoins(balance) + '</div>' +
        '<div class="stat-sub">Ranking de carteira: <strong>' + esc(rankDisplay(wallet.rank)) + '</strong></div></div>' +

        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Tempo de jogo</span><span class="stat-icon">' + icon('clock', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(formatDuration(stats.play_seconds)) + '</div>' +
        '<div class="stat-sub">Ranking de tempo: <strong>' + esc(rankDisplay(ranks.playtime)) + '</strong></div></div>' +

        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Corações</span><span class="stat-icon">' + icon('heart', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(formatNumber(hearts.length)) + '</div>' +
        '<div class="stat-sub">Corações colecionáveis obtidos</div></div>' +

        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Avisos não lidos</span><span class="stat-icon">' + icon('bell', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(formatNumber(unread)) + '</div>' +
        '<div class="stat-sub">' + (unread > 0 ? '<a href="#/portal/inbox">Ver avisos</a>' : 'Tudo em dia') + '</div></div>' +
        '</div>';

      var greeting =
        '<div class="card card-pad glow">' +
        '<div class="row-wrap between">' +
        '<div><div class="row-wrap" style="gap:8px"><h2 style="margin:0;font-size:1.25rem">Olá, ' + esc(player.name || 'jogador') + '</h2>' +
        (player.is_admin ? badge('Administrador', 'gold') : '') + '</div>' +
        '<div class="row" style="gap:4px;margin-top:4px"><span class="text-xs text-muted mono break-word">' + esc(player.uuid || '') + '</span>' + copyUuidButton(player.uuid) + '</div></div>' +
        '<div class="row-wrap">' + linkButton('#/portal/wallet', 'Carteira', 'wallet', 'btn-primary') + linkButton('#/portal/shop', 'Loja', 'shop') + '</div>' +
        '</div>' +
        (unread > 0 ? '<div class="warn-banner mt-2 mb-0">' + icon('bell', 16) + '<div class="flex-1">Você tem ' + esc(formatNumber(unread)) + ' ' + (unread === 1 ? 'aviso não lido' : 'avisos não lidos') + '. <a href="#/portal/inbox">Abrir avisos</a></div></div>' : '') +
        '</div>';

      var ranksHtml =
        '<div class="rank-mini-grid">' +
        '<div class="rank-mini"><span class="lbl">Carteira</span><span class="val">' + esc(rankDisplay(ranks.wallet)) + '</span></div>' +
        '<div class="rank-mini"><span class="lbl">Tempo de jogo</span><span class="val">' + esc(rankDisplay(ranks.playtime)) + '</span></div>' +
        '<div class="rank-mini"><span class="lbl">Mobs</span><span class="val">' + esc(rankDisplay(ranks.mobs)) + '</span></div>' +
        '<div class="rank-mini"><span class="lbl">Blocos</span><span class="val">' + esc(rankDisplay(ranks.blocks)) + '</span></div>' +
        '</div>';

      var statItems = [
        ['Mobs derrotados', 'sword', formatNumber(stats.mobs_killed)],
        ['Blocos minerados', 'cube', formatNumber(stats.blocks_mined)],
        ['Itens usados', 'box', formatNumber(stats.items_used)],
        ['Mortes', 'alert', formatNumber(stats.deaths)],
        ['Distância percorrida', 'compass', formatDistanceCm(stats.distance_cm)],
        ['Jogadores eliminados', 'user', formatNumber(stats.players_killed)]
      ];
      var statsHtml = '<div class="stat-grid">' + statItems.map(function (s) {
        return '<div class="stat-card"><div class="stat-top"><span class="stat-label">' + esc(s[0]) + '</span><span class="stat-icon">' + icon(s[1], 16) + '</span></div><div class="stat-value">' + esc(String(s[2])) + '</div></div>';
      }).join('') + '</div>' +
        '<p class="hint mt-2 mb-0">Estatísticas atualizadas em: ' + esc(stats.updated_at ? formatDate(stats.updated_at) : '—') + '</p>';

      var heartsHtml = hearts.length
        ? '<div class="hearts-chips">' + hearts.map(function (h) {
          var hh = h && typeof h === 'object' ? h : {};
          return '<span class="chip chip-gold" title="' + esc('Adquirido em ' + formatDate(hh.acquired_at) + (toNumber(hh.transfers) ? ' · ' + formatNumber(hh.transfers) + ' transferências' : '') + (toNumber(hh.progress) ? ' · progresso ' + formatNumber(hh.progress) : '')) + '">' +
            icon('heart', 13) + esc(humanize(hh.kind)) + '</span>';
        }).join('') + '</div>'
        : emptyState('Nenhum coração ainda', 'Corações colecionáveis aparecem aqui quando você os obtém no jogo.', 'heart');

      var profHtml;
      if (professions.length) {
        var rows = professions.map(function (p) {
          var pr = p && typeof p === 'object' ? p : {};
          return '<tr><td><strong>' + esc(pr.name || 'Jogador') + '</strong></td>' +
            '<td>' + esc(professionLabel(pr.main_prof)) + '</td>' +
            '<td class="num">' + esc(formatNumber(pr.main_level)) + '</td>' +
            '<td class="num">' + esc(formatNumber(pr.main_xp)) + '</td>' +
            '<td>' + esc(formatDate(pr.updated_at)) + '</td></tr>';
        }).join('');
        profHtml = tableWrap('<thead><tr><th>Jogador</th><th>Profissão</th><th class="num">Nível</th><th class="num">XP</th><th>Atualizado</th></tr></thead><tbody>' + rows + '</tbody>', true);
      } else {
        profHtml = emptyState('Nenhuma profissão registrada', 'Sua profissão principal aparece aqui conforme você evolui no jogo.', 'pickaxe');
      }

      var guildHtml;
      if (guild) {
        var role = roleLabel(guild.role);
        guildHtml = '<div class="guild-card"><div class="guild-head">' +
          '<span class="guild-emblem" style="background:' + esc(NDS.safeColor(guild.color)) + '">' + esc(String(guild.tag || guild.name || 'G').slice(0, 4)) + '</span>' +
          '<div class="guild-title"><h3>' + esc(guild.name || 'Guilda') + (guild.tag ? ' <span class="tag">' + esc(guild.tag) + '</span>' : '') + '</h3>' +
          '<div class="row-wrap mt-1"><span class="badge badge-gold">' + esc(role) + '</span><span class="text-xs text-muted">Dono: ' + esc(guild.owner_name || '—') + '</span><span class="text-xs text-muted">' + esc(formatNumber(guild.member_count)) + ' membros</span></div></div>' +
          linkButton('#/portal/guild', 'Ver guilda', 'shield', 'btn-outline') +
          '</div></div>';
      } else {
        guildHtml = emptyState('Você não participa de uma guilda', 'Crie ou entre em uma guilda pelo menu /nds no jogo. Seus convites e dados aparecerão na aba Guilda.', 'shield');
      }

      var activeDimsHtml;
      if (activeDims.length) {
        activeDimsHtml = activeDims.map(function (a) {
          var ad = a && typeof a === 'object' ? a : {};
          return '<div class="kv-row"><span class="k">' + icon('compass', 14) + ' ' + esc(dimensionLabel(ad.dimension)) + '</span>' +
            '<span class="v">' + esc(formatDate(ad.expires_at)) + ' ' + badge(statusLabel(ad.status || 'active'), statusTone(ad.status || 'active')) + '</span></div>';
        }).join('');
      } else {
        activeDimsHtml = '<p class="text-muted text-small mb-0">Nenhuma sessão ativa no momento.</p>';
      }

      ctx.contentEl.innerHTML =
        greeting +
        statCards +
        sectionCard('Seus rankings', 'trophy', ranksHtml) +
        sectionCard('Estatísticas de jogo', 'dashboard', statsHtml) +
        sectionCard('Corações', 'heart', heartsHtml, { count: hearts.length, extra: linkButton('#/portal/hearts', 'Ver todos', 'heart') }) +
        sectionCard('Profissão', 'pickaxe', profHtml, { extra: linkButton('#/portal/professions', 'Detalhes', 'pickaxe') }) +
        sectionCard('Guilda', 'shield', guildHtml) +
        sectionCard('Dimensões ativas', 'compass', activeDimsHtml, { extra: linkButton('#/portal/dimensions', 'Dimensões', 'compass') });

      NDS.attachCopyButtons(ctx.contentEl);
    });
  };

  /* ---------- wallet ---------- */

  NDS.portalLoaders.wallet = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/wallet?limit=100');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var balance = d.balance;
      var rank = d.rank;
      var ledger = asArray(d.ledger);
      var pix = asArray(d.pix);
      var welcome = d.welcome && typeof d.welcome === 'object' ? d.welcome : null;
      var daily = asArray(d.daily_claims);
      var missions = asArray(d.mission_claims);

      var summary =
        '<div class="stat-grid">' +
        '<div class="stat-card highlight"><div class="stat-top"><span class="stat-label">Saldo atual</span><span class="stat-icon">' + icon('wallet', 17) + '</span></div>' +
        '<div class="stat-value">' + formatCoins(balance) + '</div><div class="stat-sub">' + esc('Ranking: ' + (toNumber(rank) && Number(rank) > 0 ? '#' + formatNumber(rank) : '—')) + '</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Bônus de boas-vindas</span><span class="stat-icon">' + icon('gift', 17) + '</span></div>' +
        '<div class="stat-value">' + (welcome ? formatCoins(welcome.amount) : '—') + '</div><div class="stat-sub">' + esc(welcome && welcome.granted_at ? formatDate(welcome.granted_at) : 'Não concedido') + '</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Recompensas diárias</span><span class="stat-icon">' + icon('calendar', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(formatNumber(daily.length)) + '</div><div class="stat-sub">Coletas registradas</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Missões resgatadas</span><span class="stat-icon">' + icon('trophy', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(formatNumber(missions.length)) + '</div><div class="stat-sub">Diárias e semanais</div></div>' +
        '</div>';

      var ledgerRows = ledger.map(function (item) {
        var l = item && typeof item === 'object' ? item : {};
        return '<tr' + (l.refunded ? ' class="ledger-refunded"' : '') + '>' +
          '<td class="nowrap">' + esc(formatDate(l.at)) + '</td>' +
          '<td>' + badge(ledgerKindLabel(l.kind), ledgerTone(l.kind)) + '</td>' +
          '<td>' + (l.item_name || l.material ? itemCell(l.item_name, l.material) : '—') + '</td>' +
          '<td class="num">' + esc(l.qty === null || l.qty === undefined ? '—' : formatNumber(l.qty)) + '</td>' +
          '<td class="num">' + formatCoins(l.total) + '</td>' +
          '<td>' + statusOrDash(l.other) + '</td>' +
          '<td>' + (l.refunded ? badge('Estornado', 'danger') : badge('Confirmado', 'ok')) + '</td>' +
          '</tr>';
      }).join('');
      var ledgerHtml = ledger.length
        ? tableWrap('<thead><tr><th>Data</th><th>Tipo</th><th>Item</th><th class="num">Qtd.</th><th class="num">Valor</th><th>Contraparte</th><th>Status</th></tr></thead><tbody>' + ledgerRows + '</tbody>')
        : emptyState('Sem movimentações', 'Seu extrato de NDSCoins aparecerá aqui conforme você compra, vende ou recebe recompensas.', 'wallet');

      var pixRows = pix.map(function (item) {
        var p = item && typeof item === 'object' ? item : {};
        var dir = String(p.direction || '').toLowerCase();
        var isIn = dir === 'in';
        return '<tr><td>' + badge(isIn ? 'Entrada' : (dir === 'out' ? 'Saída' : humanize(p.direction)), isIn ? 'ok' : 'info') + '</td>' +
          '<td class="num"><span class="' + (isIn ? 'pix-in' : 'pix-out') + '">' + (isIn ? '+ ' : '− ') + esc(formatCoinsPlain(p.amount)) + '</span></td>' +
          '<td>' + statusOrDash(p.counterparty) + '</td>' +
          '<td class="nowrap">' + esc(formatDate(p.created_at)) + '</td></tr>';
      }).join('');
      var pixHtml = pix.length
        ? tableWrap('<thead><tr><th>Direção</th><th class="num">Valor</th><th>Contraparte</th><th>Data</th></tr></thead><tbody>' + pixRows + '</tbody>', true)
        : emptyState('Nenhuma transferência Pix', 'Transferências Pix entre jogadores aparecerão aqui.', 'send');

      var welcomeHtml = welcome
        ? '<div class="row-wrap"><span class="chip chip-gold">' + icon('gift', 14) + ' ' + formatCoins(welcome.amount) + '</span><span class="text-small text-muted">Concedido em ' + esc(formatDate(welcome.granted_at)) + '</span></div>'
        : emptyState('Sem bônus de boas-vindas', 'Se você ainda não recebeu o bônus de boas-vindas, ele aparecerá aqui quando for concedido.', 'gift');

      var dailyRows = daily.map(function (item) {
        var c = item && typeof item === 'object' ? item : {};
        return '<tr><td>' + esc(formatYmd(c.date)) + '</td><td class="num">' + formatCoins(c.amount) + '</td><td>' + esc(formatDate(c.claimed_at)) + '</td></tr>';
      }).join('');
      var dailyHtml = daily.length
        ? tableWrap('<thead><tr><th>Dia</th><th class="num">Recompensa</th><th>Resgatada em</th></tr></thead><tbody>' + dailyRows + '</tbody>', true)
        : emptyState('Nenhuma recompensa diária coletada', 'Coletas diárias de NDSCoins aparecerão aqui.', 'calendar');

      var missionRows = missions.map(function (item) {
        var m = item && typeof item === 'object' ? item : {};
        var kindKey = String(m.kind || '').toLowerCase();
        var kindLabel = kindKey === 'daily' ? 'Diária' : kindKey === 'weekly' ? 'Semanal' : humanize(m.kind);
        return '<tr><td>' + badge(kindLabel, kindKey === 'weekly' ? 'gold' : 'info') + '</td><td>' + statusOrDash(m.mission_name) + '</td><td class="num">' + formatCoins(m.reward) + '</td><td>' + esc(formatDate(m.claimed_at)) + '</td></tr>';
      }).join('');
      var missionsHtml = missions.length
        ? tableWrap('<thead><tr><th>Tipo</th><th>Missão</th><th class="num">Recompensa</th><th>Resgatada em</th></tr></thead><tbody>' + missionRows + '</tbody>', true)
        : emptyState('Nenhuma missão resgatada', 'Recompensas de missões diárias e semanais aparecerão aqui.', 'trophy');

      ctx.contentEl.innerHTML = summary +
        sectionCard('Extrato', 'wallet', ledgerHtml, { count: ledger.length }) +
        sectionCard('Transferências Pix', 'send', pixHtml, { count: pix.length }) +
        sectionCard('Bônus de boas-vindas', 'gift', welcomeHtml) +
        sectionCard('Recompensas diárias', 'calendar', dailyHtml, { count: daily.length }) +
        sectionCard('Missões', 'trophy', missionsHtml, { count: missions.length });
    });
  };

  /* ---------- shop ---------- */

  NDS.portalLoaders.shop = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/shop');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var listings = asArray(d.listings);
      var purchases = asArray(d.purchases);
      var sales = asArray(d.sales);
      var shelf = asArray(d.shelf);
      var orders = asArray(d.orders);

      function priceCell(price, mode) {
        return '<td class="num">' + formatCoins(price) + '</td><td>' + badge(priceModeLabel(mode), /lote/i.test(priceModeLabel(mode)) ? 'gold' : 'muted') + '</td>';
      }

      var listingRows = listings.map(function (item) {
        var l = item && typeof item === 'object' ? item : {};
        var removed = l.removed_at !== null && l.removed_at !== undefined && l.removed_at !== '';
        return '<tr' + (removed ? ' class="row-highlight"' : '') + '>' +
          '<td>' + itemCell(l.item_name, l.material, l.heart_kind ? 'Coração: ' + esc(humanize(l.heart_kind)) : '') + '</td>' +
          '<td class="num">' + esc(formatNumber(l.qty)) + '</td>' +
          priceCell(l.unit_price, l.price_mode) +
          '<td>' + (removed ? badge('Removido', 'danger') + '<span class="cell-sub">' + esc(formatDate(l.removed_at)) + '</span>' : badge('Ativo', 'ok')) + '</td>' +
          '<td class="nowrap">' + esc(formatDate(l.created_at)) + '</td></tr>';
      }).join('');
      var listingsHtml = listings.length
        ? tableWrap('<thead><tr><th>Item</th><th class="num">Qtd.</th><th class="num">Preço</th><th>Modo</th><th>Status</th><th>Criado em</th></tr></thead><tbody>' + listingRows + '</tbody>')
        : emptyState('Você não tem anúncios', 'Anuncie itens na loja pelo menu /nds no jogo. Seus anúncios ativos e removidos aparecerão aqui.', 'shop');

      function tradeRows(list, partyKey, partyLabel) {
        return list.map(function (item) {
          var t = item && typeof item === 'object' ? item : {};
          var refunded = t.refunded_at !== null && t.refunded_at !== undefined && t.refunded_at !== '';
          return '<tr' + (refunded ? ' class="ledger-refunded"' : '') + '>' +
            '<td><strong>' + statusOrDash(t[partyKey]) + '</strong></td>' +
            '<td>' + itemCell(t.item_name, t.material) + '</td>' +
            '<td class="num">' + esc(formatNumber(t.qty)) + '</td>' +
            '<td class="num">' + formatCoins(t.unit_price) + '</td>' +
            '<td class="num">' + formatCoins(t.total) + '</td>' +
            '<td class="num">' + formatCoins(t.tax) + '</td>' +
            '<td>' + (refunded ? badge('Estornado', 'danger') + '<span class="cell-sub">' + esc(formatDate(t.refunded_at)) + '</span>' : badge('Concluída', 'ok')) + '</td>' +
            '<td class="nowrap">' + esc(formatDate(t.created_at)) + '</td></tr>';
        }).join('');
      }
      function tradeHtml(list, partyKey, partyLabel, titleEmpty, iconName) {
        if (!list.length) return emptyState(titleEmpty, 'O histórico ficará disponível aqui conforme as negociações acontecerem.', iconName);
        return tableWrap('<thead><tr><th>' + esc(partyLabel) + '</th><th>Item</th><th class="num">Qtd.</th><th class="num">Unitário</th><th class="num">Total</th><th class="num">Taxa</th><th>Status</th><th>Data</th></tr></thead><tbody>' + tradeRows(list, partyKey, partyLabel) + '</tbody>');
      }

      var shelfRows = shelf.map(function (item) {
        var s = item && typeof item === 'object' ? item : {};
        var price = s.unit_price === null || s.unit_price === undefined ? '—' : formatCoins(s.unit_price);
        return '<tr><td class="num">' + esc(s.slot === null || s.slot === undefined ? '—' : formatNumber(s.slot)) + '</td>' +
          '<td>' + itemCell(s.item_name, s.material) + '</td>' +
          '<td class="num">' + esc(formatNumber(s.qty)) + '</td>' +
          '<td class="num">' + price + '</td>' +
          '<td>' + badge(priceModeLabel(s.price_mode), 'muted') + '</td>' +
          '<td class="nowrap">' + esc(formatDate(s.created_at)) + '</td></tr>';
      }).join('');
      var shelfHtml = shelf.length
        ? tableWrap('<thead><tr><th class="num">Slot</th><th>Item</th><th class="num">Qtd.</th><th class="num">Preço</th><th>Modo</th><th>Criado em</th></tr></thead><tbody>' + shelfRows + '</tbody>')
        : emptyState('Banca vazia', 'Itens colocados na banca de vendas aparecerão aqui.', 'box');

      var orderRows = orders.map(function (item) {
        var o = item && typeof item === 'object' ? item : {};
        var escrow = o.escrow === null || o.escrow === undefined ? '—' : (toNumber(o.escrow) !== null ? formatCoins(o.escrow) : statusOrDash(o.escrow));
        return '<tr><td>' + itemCell(o.item_name, o.material) + '</td>' +
          '<td class="num">' + esc(formatNumber(o.qty)) + '</td>' +
          '<td class="num">' + esc(formatNumber(o.remaining)) + '</td>' +
          '<td class="num">' + formatCoins(o.unit_price) + '</td>' +
          '<td>' + badge(priceModeLabel(o.price_mode), 'muted') + '</td>' +
          '<td class="num">' + escrow + '</td>' +
          '<td>' + badge(statusLabel(o.status), statusTone(o.status)) + '</td>' +
          '<td class="nowrap">' + esc(formatDate(o.created_at)) + (o.closed_at ? '<span class="cell-sub">Fechado: ' + esc(formatDate(o.closed_at)) + '</span>' : '') + '</td></tr>';
      }).join('');
      var ordersHtml = orders.length
        ? tableWrap('<thead><tr><th>Item</th><th class="num">Qtd.</th><th class="num">Restante</th><th class="num">Preço</th><th>Modo</th><th class="num">Escrow</th><th>Status</th><th>Criado em</th></tr></thead><tbody>' + orderRows + '</tbody>')
        : emptyState('Nenhum pedido', 'Pedidos de compra e entregas aparecerão aqui.', 'calendar');

      ctx.contentEl.innerHTML =
        sectionCard('Meus anúncios', 'shop', listingsHtml, { count: listings.length }) +
        sectionCard('Minhas vendas', 'diamond', tradeHtml(sales, 'buyer_name', 'Comprador', 'Nenhuma venda ainda', 'diamond'), { count: sales.length }) +
        sectionCard('Minhas compras', 'wallet', tradeHtml(purchases, 'seller_name', 'Vendedor', 'Nenhuma compra ainda', 'shop'), { count: purchases.length }) +
        sectionCard('Banca', 'box', shelfHtml, { count: shelf.length }) +
        sectionCard('Pedidos', 'calendar', ordersHtml, { count: orders.length });
    });
  };

  /* ---------- storage ---------- */

  NDS.portalLoaders.storage = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/storage');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var slots = asArray(d.slots).filter(function (s) { return s && typeof s === 'object'; });
      var lockedAt = d.locked_at;
      var isLocked = lockedAt !== null && lockedAt !== undefined && lockedAt !== '';

      var bySlot = {};
      var extras = [];
      slots.forEach(function (s) {
        var num = toNumber(s.slot);
        if (num !== null && num >= 0 && Math.floor(num) === num && num < 90) {
          if (!bySlot[num]) bySlot[num] = s;
          else extras.push(s);
        } else {
          extras.push(s);
        }
      });
      var total = 36;
      Object.keys(bySlot).forEach(function (k) {
        var idx = Number(k);
        if (idx + 1 > total) total = idx + 1;
      });
      if (extras.length) total = Math.max(total, total + extras.length);
      if (total > 90) total = 90;

      var extraIndex = 0;
      var cells = [];
      var filledCount = 0;
      var totalQty = 0;
      for (var i = 0; i < total; i++) {
        var item = bySlot[i] || (i >= 36 && extraIndex < extras.length ? extras[extraIndex++] : null);
        if (item) {
          filledCount++;
          var q = toNumber(item.qty);
          if (q !== null) totalQty += q;
          var name = item.item_name && String(item.item_name).trim() ? String(item.item_name) : humanize(String(item.material || '').replace(/_/g, ' ').toLowerCase());
          cells.push(
            '<div class="slot filled" title="' + esc(name + (item.material ? ' (' + item.material + ')' : '') + (q !== null ? ' ×' + formatNumber(q) : '')) + '">' +
            '<span class="slot-num">' + esc(formatNumber(item.slot !== undefined && item.slot !== null ? item.slot : i)) + '</span>' +
            (q !== null ? '<span class="slot-qty">' + esc(formatNumber(q)) + '</span>' : '') +
            '<span class="slot-avatar" aria-hidden="true">' + esc(String(item.material || item.item_name || '?').replace(/[^A-Za-z0-9]/g, '').slice(0, 2).toUpperCase() || '?') + '</span>' +
            '<span class="slot-name">' + esc(name) + '</span>' +
            (item.id ? '<button type="button" class="slot-sell" data-sell-id="' + esc(String(item.id)) + '" title="Vender ' + esc(name) + '">Vender</button>' : '') +
            '</div>'
          );
        } else {
          cells.push('<div class="slot empty"><span class="slot-num">' + esc(String(i)) + '</span></div>');
        }
      }

      var head =
        '<div class="storage-head">' +
        '<div class="row-wrap"><span class="chip chip-gold">' + icon('database', 14) + ' Versão ' + esc(formatNumber(d.version)) + '</span>' +
        '<span class="chip">' + icon('box', 14) + ' ' + esc(filledCount === 1 ? '1 item' : formatNumber(filledCount) + ' itens') + '</span>' +
        (totalQty > 0 ? '<span class="chip">' + icon('sparkles', 14) + ' ' + esc(formatNumber(totalQty) + ' unidades') + '</span>' : '') +
        '</div>' +
        '<span class="text-small text-muted">36 slots sincronizados com o jogo</span>' +
        '</div>';

      ctx.contentEl.innerHTML =
        '<section class="section-card">' +
        head +
        (isLocked ? warnBanner('Baú virtual bloqueado desde ' + formatDate(lockedAt) + '. Há uma sincronização pendente com o jogo; o acesso será liberado automaticamente após a reconciliação.', 'lock') : '') +
        (!slots.length ? infoBanner('Seu baú virtual está vazio no momento. Os itens aparecerão aqui conforme você guarda itens no jogo.', 'info') : '') +
        '<div class="storage-grid" aria-label="Slots do baú virtual">' + cells.join('') + '</div>' +
        '<p class="hint mt-2 mb-0">O baú virtual e o backpack craftável compartilham o mesmo inventário. Sincronize pelo menu /nds → Baú virtual no jogo.</p>' +
        '</section>';

      // "Vender" on a filled slot moves the chest row to the bench and puts it on
      // sale. The move is a write on the server, so the button is disabled while it
      // runs: a second click would find the row already out of custody and refuse,
      // but the player would read that as a bug.
      ctx.contentEl.querySelectorAll('[data-sell-id]').forEach(function (btn) {
        btn.addEventListener('click', function () { sell(btn.getAttribute('data-sell-id')); });
      });

      function sell(storageID) {
        if (!storageID) return;
        var priceEl = document.createElement('input');
        priceEl.type = 'number';
        priceEl.min = '1';
        priceEl.step = '1';
        priceEl.className = 'input';
        priceEl.placeholder = 'Preço por unidade';
        var modeEl = document.createElement('select');
        modeEl.className = 'input';
        modeEl.innerHTML = '<option value="unit">Por unidade</option><option value="wholesale">Pelo lote inteiro</option>';
        var wrap = document.createElement('div');
        wrap.className = 'stack';
        var hint = document.createElement('p');
        hint.className = 'text-small text-muted mb-0';
        hint.textContent = 'O item sai do baú e vai para a sua prateleira com este preço. Se o anúncio não for confirmado, ele continua na prateleira e pode ser anunciado depois.';
        wrap.appendChild(priceEl);
        wrap.appendChild(modeEl);
        wrap.appendChild(hint);

        var ctrl = NDS.openModal({ title: 'Vender do baú', iconName: 'shop', size: 'sm' });
        if (!ctrl) return;
        ctrl.bodyEl.appendChild(wrap);
        var cancelBtn = document.createElement('button');
        cancelBtn.type = 'button';
        cancelBtn.className = 'btn btn-outline';
        cancelBtn.textContent = 'Cancelar';
        cancelBtn.addEventListener('click', function () { ctrl.close(); });
        var okBtn = document.createElement('button');
        okBtn.type = 'button';
        okBtn.className = 'btn btn-primary';
        okBtn.textContent = 'Anunciar';
        okBtn.addEventListener('click', async function () {
          var price = toNumber(priceEl.value);
          if (price === null || price <= 0) {
            toast('Informe um preço maior que zero.', 'error');
            return;
          }
          okBtn.disabled = true;
          okBtn.textContent = 'Movendo...';
          try {
            var moved = await api('/api/portal/me/storage/' + encodeURIComponent(storageID) + '/sell', {
              method: 'POST',
              body: { price: price, price_mode: modeEl.value }
            });
            var shelfID = moved && moved.shelf && moved.shelf.id ? String(moved.shelf.id) : '';
            if (shelfID) {
              await api('/api/portal/me/shelf/' + encodeURIComponent(shelfID) + '/announce', { method: 'POST', body: {} });
            }
            ctrl.close();
            toast('Item anunciado na loja.', 'success');
            ctx.reload();
          } catch (err) {
            okBtn.disabled = false;
            okBtn.textContent = 'Anunciar';
            if (NDS.handleGuardedError(err)) return;
            toast((err && err.message) || 'Não foi possível vender agora.', 'error');
          }
        });
        ctrl.footerEl.appendChild(cancelBtn);
        ctrl.footerEl.appendChild(okBtn);
      }
    });
  };

  /* ---------- pets ---------- */

  NDS.portalLoaders.pets = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/pets');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var catalog = asArray(d.catalog).filter(function (p) { return p && typeof p === 'object'; });
      var purchases = asArray(d.purchases).filter(function (p) { return p && typeof p === 'object'; });

      var catalogHtml = catalog.length
        ? '<div class="grid-auto">' + catalog.map(function (p) {
          var enabled = p.enabled !== false;
          return '<article class="pet-card' + (enabled ? '' : ' disabled') + '">' +
            '<div class="pet-head"><h3>' + esc(p.display_name || humanize(p.id)) + '</h3>' + (enabled ? badge('Disponível', 'ok') : badge('Indisponível', 'muted')) + '</div>' +
            (p.description ? '<p class="pet-desc">' + esc(p.description) + '</p>' : '') +
            (p.ability_description ? '<div class="pet-ability"><strong>Habilidade</strong>' + esc(p.ability_description) + '</div>' : '') +
            '<div class="pet-foot"><span>' + formatCoins(p.price) + '</span><span class="text-xs text-muted">Loja de pets</span></div>' +
            '</article>';
        }).join('') + '</div>'
        : emptyState('Catálogo de pets vazio', 'Novos pets aparecerão aqui quando estiverem disponíveis.', 'paw');

      var rows = purchases.map(function (p) {
        return '<tr><td>' + itemCell(p.species_name || humanize(p.species), p.species) + '</td>' +
          '<td class="num">' + formatCoins(p.price) + '</td>' +
          '<td>' + badge(statusLabel(p.status), statusTone(p.status)) + '</td>' +
          '<td class="nowrap">' + esc(formatDate(p.created_at)) + '</td>' +
          '<td class="nowrap">' + esc(formatDate(p.updated_at)) + '</td></tr>';
      }).join('');
      var purchasesHtml = purchases.length
        ? tableWrap('<thead><tr><th>Espécie</th><th class="num">Preço</th><th>Status</th><th>Criado em</th><th>Atualizado em</th></tr></thead><tbody>' + rows + '</tbody>', true)
        : emptyState('Nenhuma compra de pet', 'Suas compras e status de entrega aparecerão aqui.', 'paw');

      ctx.contentEl.innerHTML =
        (d.game_owned_note ? infoBanner(String(d.game_owned_note), 'info') : '') +
        sectionCard('Catálogo de pets', 'paw', catalogHtml, { count: catalog.length }) +
        sectionCard('Minhas compras', 'gift', purchasesHtml, { count: purchases.length });
    });
  };

  /* ---------- hearts ---------- */

  NDS.portalLoaders.hearts = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/hearts');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var owned = asArray(d.owned).filter(function (h) { return h && typeof h === 'object'; });
      var total = d.total;

      var summary =
        '<div class="stat-grid">' +
        '<div class="stat-card highlight"><div class="stat-top"><span class="stat-label">Seus corações</span><span class="stat-icon">' + icon('heart', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(formatNumber(owned.length)) + '</div><div class="stat-sub">Corações colecionáveis obtidos</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Total</span><span class="stat-icon">' + icon('sparkles', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(formatNumber(total)) + '</div><div class="stat-sub">Total registrado de corações</div></div>' +
        '</div>';

      var cards = owned.length
        ? '<div class="grid-auto">' + owned.map(function (h) {
          var transfers = toNumber(h.transfers);
          var progress = toNumber(h.progress);
          return '<article class="heart-card">' +
            '<div class="heart-head"><span class="heart-icon">' + icon('heart', 18) + '</span><span class="heart-name">' + esc(humanize(h.kind)) + '</span></div>' +
            '<div class="heart-meta">' +
            '<span>' + icon('calendar', 12) + ' Adquirido em ' + esc(formatDate(h.acquired_at)) + '</span>' +
            '<span>' + icon('refresh', 12) + ' ' + esc(formatNumber(transfers)) + ' transferências</span>' +
            '<span>' + icon('sparkles', 12) + ' Progresso: ' + esc(progress !== null ? formatNumber(progress) : '—') + '</span>' +
            '</div></article>';
        }).join('') + '</div>'
        : emptyState('Você ainda não possui corações', 'Corações colecionáveis são obtidos em encontros PvE e receitas especiais no jogo.', 'heart');

      ctx.contentEl.innerHTML = summary +
        sectionCard('Corações obtidos', 'heart', cards, { count: owned.length }) +
        infoBanner('Cada coração concede vida extra e habilidades passivas exclusivas. A coleção completa pode ser vista no menu /nds → Corações.', 'info');
    });
  };

  /* ---------- professions ---------- */

  NDS.portalLoaders.professions = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/professions');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var players = asArray(d.players).filter(function (p) { return p && typeof p === 'object'; });
      var rank = toNumber(d.rank);
      var total = toNumber(d.total);
      var first = players.length ? players[0] : null;

      var summary =
        '<div class="stat-grid">' +
        '<div class="stat-card highlight"><div class="stat-top"><span class="stat-label">Ranking</span><span class="stat-icon">' + icon('trophy', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(rank && rank > 0 ? '#' + formatNumber(rank) : '—') + '</div><div class="stat-sub">' + esc(total !== null ? 'de ' + formatNumber(total) + ' jogadores' : 'Ranking de profissões') + '</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Profissão principal</span><span class="stat-icon">' + icon('pickaxe', 17) + '</span></div>' +
        '<div class="stat-value" style="font-size:1.1rem">' + esc(first ? professionLabel(first.main_prof) : '—') + '</div><div class="stat-sub">Espelhada no portal</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Nível</span><span class="stat-icon">' + icon('sparkles', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(first ? formatNumber(first.main_level) : '—') + '</div><div class="stat-sub">Nível atual</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">Experiência</span><span class="stat-icon">' + icon('fire', 17) + '</span></div>' +
        '<div class="stat-value">' + esc(first ? formatNumber(first.main_xp) : '—') + '</div><div class="stat-sub">XP acumulado</div></div>' +
        '</div>';

      var content;
      if (players.length) {
        var rows = players.map(function (p) {
          return '<tr><td><strong>' + esc(p.name || 'Jogador') + '</strong></td>' +
            '<td>' + esc(professionLabel(p.main_prof)) + '<span class="cell-sub mono">' + esc(p.main_prof || '—') + '</span></td>' +
            '<td class="num">' + esc(formatNumber(p.main_level)) + '</td>' +
            '<td class="num">' + esc(formatNumber(p.main_xp)) + '</td>' +
            '<td>' + esc(formatDate(p.updated_at)) + '</td></tr>';
        }).join('');
        content = tableWrap('<thead><tr><th>Jogador</th><th>Profissão</th><th class="num">Nível</th><th class="num">XP</th><th>Atualizado</th></tr></thead><tbody>' + rows + '</tbody>', true);
      } else {
        content = emptyState('Nenhuma profissão registrada', 'Pratique atividades no jogo para ganhar XP e aparecer aqui.', 'pickaxe');
      }

      ctx.contentEl.innerHTML = summary +
        sectionCard('Profissões', 'pickaxe', content, { count: players.length }) +
        infoBanner('Apenas a profissão principal é espelhada no portal. Para trocar de profissão ou consultar todas as habilidades, use o menu /nds → Profissões no jogo.', 'info');
    });
  };

  /* ---------- guild ---------- */

  NDS.portalLoaders.guild = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/guild');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var guilds = asArray(d.guilds).filter(function (g) { return g && typeof g === 'object'; });
      var invites = asArray(d.invites).filter(function (i) { return i && typeof i === 'object'; });

      var invitesHtml = invites.length
        ? '<div class="stack" style="gap:8px">' + invites.map(function (inv) {
          return '<div class="notice-item"><span class="notice-icon">' + icon('message', 15) + '</span>' +
            '<div class="flex-1"><div class="notice-text"><strong>' + esc(inv.guild_name || 'Guilda') + '</strong>' + (inv.tag ? ' <span class="badge badge-gold">' + esc(inv.tag) + '</span>' : '') + '</div>' +
            '<div class="notice-meta">Convite de ' + esc(inv.invited_by || '—') + ' • ' + esc(formatDate(inv.created_at)) + '</div></div></div>';
        }).join('') + '</div>' +
          '<p class="hint mt-2 mb-0">Aceite ou recuse convites dentro do jogo em /nds → Guildas.</p>'
        : emptyState('Nenhum convite pendente', 'Convites para guildas aparecerão aqui.', 'message');

      var guildsHtml;
      if (guilds.length) {
        guildsHtml = '<div class="stack">' + guilds.map(function (g) {
          var color = NDS.safeColor(g.color);
          var tag = g.tag ? String(g.tag) : '';
          var name = g.name ? String(g.name) : 'Guilda';
          var emblem = (tag || name).slice(0, 4).toUpperCase();
          var members = asArray(g.members).filter(function (m) { return m && typeof m === 'object'; });
          var messages = asArray(g.recent_messages).filter(function (m) { return m && typeof m === 'object'; });
          var active = g.active !== false;
          var membersHtml = members.length
            ? '<div class="member-list">' + members.map(function (m) {
              var isOwner = g.owner_uuid && m.uuid && String(g.owner_uuid) === String(m.uuid);
              return '<div class="member-row"><span class="m-name">' + esc(m.name || 'Jogador') + (isOwner ? ' ' + badge('Dono', 'gold') : '') + '</span>' +
                '<span class="m-meta">' + esc(roleLabel(m.role)) + ' • desde ' + esc(formatDate(m.joined_at)) + '</span></div>';
            }).join('') + '</div>'
            : '<p class="text-small text-muted mb-0">Nenhum membro listado.</p>';
          var messagesHtml = messages.length
            ? '<div class="message-list">' + messages.map(function (msg) {
              return '<div class="message-item"><div class="msg-head"><span class="msg-author">' + esc(msg.player_name || 'Jogador') + '</span><span>' + esc(formatDate(msg.created_at)) + '</span></div>' +
                '<div class="msg-body">' + esc(msg.body || '') + '</div></div>';
            }).join('') + '</div>'
            : '<p class="text-small text-muted mb-0">Sem mensagens recentes.</p>';

          return '<article class="guild-card">' +
            '<div class="guild-head">' +
            '<span class="guild-emblem" style="background:' + esc(color) + '">' + esc(emblem) + '</span>' +
            '<div class="guild-title"><h3>' + esc(name) + (tag ? ' <span class="tag">' + esc(tag) + '</span>' : '') + '</h3>' +
            '<div class="row-wrap mt-1">' + badge(roleLabel(g.role), 'gold') + (active ? badge('Ativa', 'ok') : badge('Inativa', 'muted')) +
            '<span class="text-xs text-muted">Dono: ' + esc(g.owner_name || '—') + '</span>' +
            '<span class="text-xs text-muted">' + esc(formatNumber(members.length)) + ' membros</span></div></div>' +
            '</div>' +
            '<div class="guild-body">' +
            '<div class="grid-2">' +
            '<div><p class="mini-title">Membros</p>' + membersHtml + '</div>' +
            '<div><p class="mini-title">Mural recente</p>' + messagesHtml + '</div>' +
            '</div>' +
            '<div class="row-wrap"><span class="text-xs text-muted">Criada em ' + esc(formatDate(g.created_at)) + '</span></div>' +
            '</div></article>';
        }).join('') + '</div>';
      } else {
        guildsHtml = emptyState('Você não está em uma guilda', 'Crie ou entre em uma guilda pelo menu /nds no jogo para ver membros e mensagens aqui.', 'shield');
      }

      ctx.contentEl.innerHTML =
        sectionCard('Convites', 'message', invitesHtml, { count: invites.length }) +
        sectionCard('Minhas guildas', 'shield', guildsHtml, { count: guilds.length });
    });
  };

  /* ---------- polls ---------- */

  NDS.portalLoaders.polls = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/polls');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var polls = asArray(d.polls).filter(function (p) { return p && typeof p === 'object' && p.slug; });
      var voting = null;

      function pollHTML(poll) {
        var ended = poll.ended === true;
        var visible = poll.show_results === true;
        var options = asArray(poll.options).filter(function (o) { return o && typeof o === 'object' && o.id; });
        var myVote = poll.my_vote !== null && poll.my_vote !== undefined ? String(poll.my_vote) : '';
        var total = toNumber(poll.total_votes);
        var sumVotes = 0;
        options.forEach(function (o) { var v = toNumber(o.votes); if (v !== null) sumVotes += v; });
        if (total === null) total = sumVotes;
        if (visible && total <= 0) total = sumVotes;

        var optionsHtml = options.map(function (opt) {
          var optId = String(opt.id);
          var isMine = myVote && myVote === optId;
          var votes = visible ? toNumber(opt.votes) : null;
          var pct = visible && votes !== null && total > 0 ? Math.max(0, Math.min(100, Math.round((votes / total) * 100))) : null;
          var pending = voting && voting.slug === poll.slug && voting.optionId === optId;
          var disabled = ended || (!!voting);
          var btnLabel = isMine ? 'Seu voto' : (poll.my_vote ? 'Trocar voto' : 'Votar');
          var btn = '<button type="button" class="btn btn-sm ' + (isMine ? 'btn-outline' : 'btn-primary') + ' poll-vote-btn" data-vote-slug="' + esc(poll.slug) + '" data-vote-option="' + esc(optId) + '"' + (disabled ? ' disabled' : '') + '>' +
            (pending ? '<span class="spin" aria-hidden="true"></span> Registrando...' : (isMine ? icon('check', 14) + ' ' + esc(btnLabel) : esc(btnLabel))) + '</button>';
          return '<div class="poll-option' + (isMine ? ' my-vote' : '') + '">' +
            '<div class="poll-option-top">' +
            '<span class="poll-option-label">' + esc(opt.label || 'Opção') + (isMine ? ' ' + badge('Seu voto', 'gold') : '') + '</span>' +
            '<span class="poll-option-right">' +
            (visible ? '<span class="poll-votes">' + esc(formatNumber(votes !== null ? votes : 0)) + ' ' + (toNumber(votes) === 1 ? 'voto' : 'votos') + '</span><span class="poll-percent">' + esc(pct !== null ? pct + '%' : '—') + '</span>' : '') +
            btn +
            '</span></div>' +
            (visible && pct !== null ? '<div class="progress-track"><div class="progress-fill" style="width:' + pct + '%"></div></div>' : '') +
            '</div>';
        }).join('');

        var metaParts = [];
        metaParts.push('<span>Por ' + esc(poll.owner_name || 'Administração') + '</span>');
        if (poll.ends_at) {
          metaParts.push('<span>' + (ended ? 'Encerrada em ' : 'Encerra em ') + esc(formatDate(poll.ends_at)) + '</span>');
        }
        if (visible) metaParts.push('<span>' + esc(formatNumber(total)) + ' ' + (toNumber(total) === 1 ? 'voto' : 'votos') + '</span>');

        var note = '';
        if (!visible && poll.hide_results && !ended) {
          note = '<div class="poll-note">' + icon('lock', 15) + '<span>Resultados em suspense: os votos ficam ocultos até a enquete ser encerrada.</span></div>';
        } else if (!visible) {
          note = '<div class="poll-note">' + icon('lock', 15) + '<span>Os resultados desta enquete não estão disponíveis no momento.</span></div>';
        }

        return '<article class="poll-card' + (ended ? ' ended' : '') + '" data-poll-slug="' + esc(poll.slug) + '">' +
          '<div class="poll-head">' +
          '<div><h3 class="poll-title">' + esc(poll.title || 'Enquete') + '</h3>' +
          '<div class="poll-meta">' + metaParts.join('<span class="dot-sep">•</span>') + '</div></div>' +
          '<div class="row-wrap">' + (ended ? badge('Encerrada', 'muted') : badge('Em andamento', 'ok')) + (poll.hide_results ? badge('Suspense', 'warn') : '') + '</div>' +
          '</div>' +
          '<div class="poll-options">' + (optionsHtml || '<p class="text-small text-muted mb-0">Esta enquete não possui opções.</p>') + '</div>' +
          note +
          '</article>';
      }

      function paint() {
        var listHtml = polls.length
          ? '<div class="stack">' + polls.map(pollHTML).join('') + '</div>'
          : emptyState('Nenhuma enquete disponível', 'Quando a administração criar enquetes, elas aparecerão aqui para votação.', 'poll');
        ctx.contentEl.innerHTML = listHtml;
        var buttons = ctx.contentEl.querySelectorAll('[data-vote-slug]');
        buttons.forEach(function (btn) {
          btn.addEventListener('click', function () { castVote(btn.getAttribute('data-vote-slug'), btn.getAttribute('data-vote-option')); });
        });
      }

      async function castVote(slug, optionId) {
        if (voting || !slug || !optionId) return;
        voting = { slug: slug, optionId: optionId };
        paint();
        try {
          var res = await api('/api/portal/me/polls/' + encodeURIComponent(slug) + '/vote', {
            method: 'POST',
            body: { option_id: optionId }
          });
          var updated = res && res.poll && typeof res.poll === 'object' ? res.poll : null;
          if (updated) {
            var idx = -1;
            for (var i = 0; i < polls.length; i++) {
              if (String(polls[i].slug) === String(slug)) { idx = i; break; }
            }
            if (idx >= 0) polls[idx] = updated; else polls.unshift(updated);
            voting = null;
            if (ctx.token !== NDS.state.renderToken || !ctx.contentEl.isConnected) return;
            paint();
            toast('Voto registrado!', 'success');
          } else {
            voting = null;
            if (ctx.token !== NDS.state.renderToken) return;
            toast('Voto registrado!', 'success');
            ctx.reload();
          }
        } catch (err) {
          voting = null;
          if (ctx.token !== NDS.state.renderToken) return;
          if (NDS.handleGuardedError(err)) return;
          toast((err && err.message) || 'Não foi possível registrar o voto.', 'error');
          if (err && (err.status === 409 || err.status === 404)) {
            ctx.reload();
          } else if (ctx.contentEl.isConnected) {
            paint();
          }
        }
      }

      paint();
    });
  };

  /* ---------- inbox ---------- */

  NDS.portalLoaders.inbox = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/inbox');
    }, function (data) {
      var snap = {
        count: toNumber(data && data.count) || 0,
        since: data && data.since ? data.since : null,
        events: asArray(data && data.events).filter(function (e) { return e && typeof e === 'object'; })
      };
      NDS.setUnreadBadge(snap.count);
      var marking = false;

      function bodyHTML() {
        var unread = snap.count > 0 ? Math.floor(snap.count) : 0;
        var head =
          '<div class="stat-grid">' +
          '<div class="stat-card' + (unread > 0 ? ' highlight' : '') + '"><div class="stat-top"><span class="stat-label">Avisos não lidos</span><span class="stat-icon">' + icon('bell', 17) + '</span></div>' +
          '<div class="stat-value">' + esc(formatNumber(unread)) + '</div><div class="stat-sub">' + (unread > 0 ? 'Há novidades para você' : 'Tudo em dia') + '</div></div>' +
          '<div class="stat-card"><div class="stat-top"><span class="stat-label">Eventos recentes</span><span class="stat-icon">' + icon('message', 17) + '</span></div>' +
          '<div class="stat-value">' + esc(formatNumber(snap.events.length)) + '</div><div class="stat-sub">No histórico exibido</div></div>' +
          '<div class="stat-card"><div class="stat-top"><span class="stat-label">Marcador (desde)</span><span class="stat-icon">' + icon('clock', 17) + '</span></div>' +
          '<div class="stat-value" style="font-size:1rem">' + esc(snap.since ? formatDate(snap.since) : '—') + '</div><div class="stat-sub">Última leitura</div></div>' +
          '<div class="stat-card"><div class="stat-top"><span class="stat-label">Ações</span><span class="stat-icon">' + icon('check', 17) + '</span></div>' +
          '<button type="button" class="btn btn-primary btn-sm" data-mark-read' + (unread <= 0 || marking ? ' disabled' : '') + '>' +
          (marking ? '<span class="spin" aria-hidden="true"></span> Marcando...' : icon('check', 15) + ' Marcar todas como lidas') + '</button>' +
          '<div class="stat-sub">' + (unread > 0 ? unread + (unread === 1 ? ' aviso pendente' : ' avisos pendentes') : 'Nenhum aviso pendente') + '</div></div>' +
          '</div>';

        var eventsHtml = snap.events.length
          ? '<div class="notice-list">' + snap.events.map(function (ev) {
            var kindLabel = inboxKindLabel(ev.kind);
            return '<div class="notice-item">' +
              '<span class="notice-icon">' + icon('bell', 15) + '</span>' +
              '<div class="flex-1"><div class="entry-head" style="margin-bottom:3px"><span class="notice-text" style="font-weight:700">' + esc(ev.title || 'Aviso') + '</span>' +
              (ev.kind ? badge(kindLabel, 'info') : '') + '</div>' +
              (ev.detail ? '<div class="notice-text">' + esc(ev.detail) + '</div>' : '') +
              '<div class="notice-meta">' + esc(formatDate(ev.at)) + ' • ' + esc(formatRelative(ev.at)) + (ev.material ? ' • <span class="mono">' + esc(ev.material) + '</span>' : '') + '</div>' +
              '</div></div>';
          }).join('') + '</div>'
          : emptyState('Nenhum aviso', 'Vendas, enquetes, guildas e comunicados aparecerão aqui.', 'bell');

        return head + '<section class="section-card"><div class="section-card-head"><div class="section-card-title">' + icon('bell', 17) + 'Histórico de avisos<span class="count">' + esc(formatNumber(snap.events.length)) + '</span></div></div>' + eventsHtml + '</section>';
      }

      function paint() {
        ctx.contentEl.innerHTML = bodyHTML();
        var btn = ctx.contentEl.querySelector('[data-mark-read]');
        if (btn) btn.addEventListener('click', markRead);
      }

      async function markRead() {
        if (marking || snap.count <= 0) return;
        marking = true;
        paint();
        try {
          await api('/api/portal/me/inbox/read', { method: 'POST' });
          snap.count = 0;
          marking = false;
          NDS.setUnreadBadge(0);
          if (ctx.token !== NDS.state.renderToken || !ctx.contentEl.isConnected) return;
          paint();
          toast('Avisos marcados como lidos.', 'success');
        } catch (err) {
          marking = false;
          if (ctx.token !== NDS.state.renderToken) return;
          if (NDS.handleGuardedError(err)) return;
          if (ctx.contentEl.isConnected) paint();
          toast((err && err.message) || 'Não foi possível marcar os avisos como lidos.', 'error');
        }
      }

      paint();
    });
  };

  /* ---------- dimensions ---------- */

  NDS.portalLoaders.dimensions = function (ctx) {
    return loadTab(ctx, function () {
      return api('/api/portal/me/dimensions');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var config = d.config && typeof d.config === 'object' ? d.config : {};
      var sessions = asArray(d.sessions).filter(function (s) { return s && typeof s === 'object'; });
      var dims = ['nether', 'end'];

      var configHtml = '<div class="dim-config-grid">' + dims.map(function (key) {
        var cfg = config[key] && typeof config[key] === 'object' ? config[key] : {};
        var label = dimensionLabel(key);
        return '<div class="dim-config-card">' +
          '<div class="dim-name"><span class="notice-icon">' + icon(key === 'nether' ? 'fire' : 'compass', 16) + '</span>' + esc(label) + '</div>' +
          '<div class="dim-price">' + formatCoins(cfg.price) + '</div>' +
          '<div class="dim-duration">' + icon('clock', 13) + ' Duração: ' + esc(formatDuration(cfg.duration_seconds)) + '</div>' +
          '</div>';
      }).join('') + '</div>' +
        infoBanner('A compra de passagens é feita dentro do jogo em /nds → Dimensões. O portal exibe os preços atuais e o histórico das suas sessões.', 'info');

      var rows = sessions.map(function (s) {
        var status = String(s.status || '').toLowerCase();
        var active = status === 'active';
        var expiresIso = s.expires_at || '';
        var countdown = '';
        if (active && expiresIso) {
          var remaining = NDS.formatRemaining(expiresIso);
          countdown = '<span class="cell-sub" data-expires="' + esc(expiresIso) + '">' + esc(remaining || '') + '</span>';
        }
        return '<tr>' +
          '<td><strong>' + esc(dimensionLabel(s.dimension)) + '</strong>' + (s.id !== null && s.id !== undefined ? '<span class="cell-sub">#' + esc(String(s.id)) + '</span>' : '') + '</td>' +
          '<td class="num">' + formatCoins(s.price) + '</td>' +
          '<td class="num">' + esc(formatDuration(s.duration_seconds)) + '</td>' +
          '<td class="nowrap">' + esc(formatDate(s.purchased_at)) + '</td>' +
          '<td class="nowrap">' + esc(s.expires_at ? formatDate(s.expires_at) : '—') + countdown + '</td>' +
          '<td>' + badge(statusLabel(s.status), statusTone(s.status)) + '</td>' +
          '<td>' + statusOrDash(s.end_reason) + '</td>' +
          '</tr>';
      }).join('');
      var sessionsHtml = sessions.length
        ? tableWrap('<thead><tr><th>Dimensão</th><th class="num">Preço</th><th class="num">Duração</th><th>Comprada em</th><th>Expira em</th><th>Status</th><th>Motivo do término</th></tr></thead><tbody>' + rows + '</tbody>')
        : emptyState('Nenhuma sessão de dimensão', 'Suas passagens para o Nether e o End aparecerão aqui depois da compra no jogo.', 'compass');

      ctx.contentEl.innerHTML =
        sectionCard('Preços das passagens', 'compass', configHtml) +
        sectionCard('Histórico de sessões', 'history', sessionsHtml, { count: sessions.length });
      if (typeof NDS.updateCountdowns === 'function') NDS.updateCountdowns();
    });
  };
})();
