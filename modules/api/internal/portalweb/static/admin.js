/* ==========================================================================
   Nascer do Sol — Painel administrativo (tabs & actions)
   ========================================================================== */
(function () {
  'use strict';

  var NDS = window.NDS;
  if (!NDS) return;

  var esc = NDS.esc;
  var icon = NDS.icon;
  var api = NDS.api;
  var toast = NDS.toast;
  var formatNumber = NDS.formatNumber;
  var formatCoins = NDS.formatCoins;
  var formatCoinsPlain = NDS.formatCoinsPlain;
  var formatDuration = NDS.formatDuration;
  var formatDate = NDS.formatDate;
  var formatRelative = NDS.formatRelative;
  var formatYmd = NDS.formatYmd;
  var humanize = NDS.humanize;
  var professionLabel = NDS.professionLabel;
  var priceModeLabel = NDS.priceModeLabel;
  var badge = NDS.badge;
  var emptyState = NDS.emptyState;
  var toNumber = NDS.toNumber;
  var asArray = NDS.asArray;

  /* ------------------------------------------------------------------------
     Shared helpers
     ------------------------------------------------------------------------ */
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

  function infoBanner(text, iconName) {
    return '<div class="info-banner">' + icon(iconName || 'info', 16) + '<div class="flex-1">' + esc(text) + '</div></div>';
  }

  function itemAvatar(material, itemName) {
    var src = String(material || itemName || '?').replace(/[^A-Za-z0-9]/g, '');
    return '<span class="item-avatar" aria-hidden="true">' + esc(src.slice(0, 2) || '?') + '</span>';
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

  function jsonBlock(label, value) {
    if (value === null || value === undefined) return '';
    var text;
    try {
      text = JSON.stringify(value, null, 2);
    } catch (e) {
      text = String(value);
    }
    if (text === undefined) text = String(value);
    return '<div class="json-box"><h4>' + esc(label) + '</h4><pre class="json-block">' + esc(text) + '</pre></div>';
  }

  function statusOrDash(value) {
    return value === null || value === undefined || value === '' ? '—' : esc(String(value));
  }

  function guardedToast(err) {
    if (NDS.handleGuardedError(err)) return true;
    toast((err && err.message) || 'Não foi possível concluir a ação.', 'error');
    return false;
  }

  var playersState = { q: '', offset: 0, limit: 50, total: 0 };
  var listingsState = { status: 'all', q: '' };
  var auditState = { q: '' };

  /* ------------------------------------------------------------------------
     Admin: overview
     ------------------------------------------------------------------------ */
  NDS.adminLoaders.overview = function (ctx) {
    return NDS.loadTab(ctx, function () {
      return api('/api/portal/admin/overview');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var metrics = d.metrics && typeof d.metrics === 'object' ? d.metrics : {};
      var charts = d.charts && typeof d.charts === 'object' ? d.charts : {};
      var recentSales = asArray(d.recent_sales).filter(function (s) { return s && typeof s === 'object'; });
      var recentAudit = asArray(d.recent_audit).filter(function (a) { return a && typeof a === 'object'; });

      var metricDefs = [
        ['players', 'Jogadores', 'users', 'num'],
        ['wallets_total', 'Carteiras', 'wallet', 'num'],
        ['wallets_avg', 'Saldo médio', 'diamond', 'num'],
        ['listings_live', 'Anúncios ativos', 'shop', 'num'],
        ['sales_count', 'Vendas', 'shop', 'num'],
        ['sales_volume', 'Volume de vendas', 'diamond', 'coins'],
        ['sales_tax', 'Taxas arrecadadas', 'wallet', 'coins'],
        ['sales_today', 'Vendas hoje', 'calendar', 'num'],
        ['guilds_active', 'Guildas ativas', 'shield', 'num'],
        ['guild_members', 'Membros de guildas', 'users', 'num'],
        ['open_polls', 'Enquetes abertas', 'poll', 'num'],
        ['total_polls', 'Total de enquetes', 'poll', 'num'],
        ['hearts_owned', 'Corações possuídos', 'heart', 'num'],
        ['professions_tracked', 'Profissões acompanhadas', 'pickaxe', 'num'],
        ['pets_species', 'Espécies de pets', 'paw', 'num'],
        ['pets_sold', 'Pets vendidos', 'paw', 'num'],
        ['changelog_entries', 'Entradas no changelog', 'book', 'num'],
        ['notices', 'Avisos', 'megaphone', 'num'],
        ['dimension_active', 'Sessões de dimensão ativas', 'compass', 'num'],
        ['audit_entries', 'Registros de auditoria', 'history', 'num']
      ];
      var metricsHtml = '<div class="metrics-grid">' + metricDefs.map(function (m) {
        var val = metrics[m[0]];
        var formatted = m[3] === 'coins' ? formatCoins(val) : esc(formatNumber(val));
        return '<div class="metric-card compact">' +
          '<span class="metric-icon">' + icon(m[2], 16) + '</span>' +
          '<span class="metric-body"><span class="metric-value">' + formatted + '</span><span class="metric-label">' + esc(m[1]) + '</span></span>' +
          '</div>';
      }).join('') + '</div>';

      // Sales by day chart (last 14 days ascending).
      var salesDays = asArray(charts.sales_by_day).filter(function (s) { return s && typeof s === 'object'; });
      var chartHtml;
      if (salesDays.length) {
        var maxVol = 0;
        var totalVol = 0;
        var totalCount = 0;
        var totalTax = 0;
        salesDays.forEach(function (day) {
          var v = toNumber(day.volume);
          if (v !== null && v > maxVol) maxVol = v;
          if (v !== null) totalVol += v;
          var c = toNumber(day.count);
          if (c !== null) totalCount += c;
          var t = toNumber(day.tax);
          if (t !== null) totalTax += t;
        });
        var bars = salesDays.map(function (day) {
          var vol = toNumber(day.volume) || 0;
          var count = toNumber(day.count) || 0;
          var tax = toNumber(day.tax) || 0;
          var heightPx = maxVol > 0 ? Math.max(3, Math.round((vol / maxVol) * 128)) : 3;
          var rawDate = typeof day.date === 'string' ? day.date : '';
          var label = rawDate.length >= 10 ? rawDate.slice(8, 10) + '/' + rawDate.slice(5, 7) : humanize(rawDate);
          var tip = formatDateShort(rawDate) + ': ' + count + (count === 1 ? ' venda' : ' vendas') + ' · ' + formatCoinsPlain(vol) + ' · taxa ' + formatCoinsPlain(tax);
          return '<div class="bar-col" tabindex="0" title="' + esc(tip) + '" aria-label="' + esc(tip) + '">' +
            '<span class="bar-tip">' + esc(tip) + '</span>' +
            '<div class="bar-track"><div class="bar-fill' + (vol > 0 ? '' : ' zero') + '" style="height:' + heightPx + 'px"></div></div>' +
            '<span class="bar-label">' + esc(label) + '</span></div>';
        }).join('');
        chartHtml = '<div class="chart-card">' +
          '<div class="chart-head"><div class="chart-title">' + icon('poll', 16) + ' Vendas por dia (últimos 14 dias)</div>' +
          '<div class="row-wrap"><span class="chip">' + esc(formatNumber(totalCount)) + ' vendas</span><span class="chip chip-gold">' + formatCoins(totalVol) + '</span><span class="chip">Taxas: ' + formatCoins(totalTax) + '</span></div></div>' +
          '<div class="bars-chart">' + bars + '</div>' +
          '</div>';
      } else {
        chartHtml = sectionCard('Vendas por dia', 'poll', emptyState('Sem dados de vendas', 'Ainda não há vendas registradas nos últimos dias.', 'poll'));
      }

      // Wallet distribution horizontal bars.
      var dist = asArray(charts.wallets_distribution).filter(function (b) { return b && typeof b === 'object'; });
      var distHtml;
      if (dist.length) {
        var maxCount = 0;
        dist.forEach(function (b) { var c = toNumber(b.count); if (c !== null && c > maxCount) maxCount = c; });
        distHtml = '<div class="h-bars">' + dist.map(function (b) {
          var c = toNumber(b.count) || 0;
          var pct = maxCount > 0 ? Math.max(0, Math.min(100, (c / maxCount) * 100)) : 0;
          return '<div class="h-bar-row"><span class="h-bar-label">' + esc(b.label || '—') + '</span>' +
            '<div class="h-bar-track"><div class="h-bar-fill" style="width:' + pct.toFixed(1) + '%"></div></div>' +
            '<span class="h-bar-count">' + esc(formatNumber(c)) + '</span></div>';
        }).join('') + '</div>';
      } else {
        distHtml = emptyState('Sem distribuição', 'A distribuição de saldos aparecerá quando houver carteiras.', 'wallet');
      }

      function rankListHtml(list, fmt) {
        var entries = asArray(list).filter(function (r) { return r && typeof r === 'object'; });
        if (!entries.length) return emptyState('Sem dados', 'Nenhum jogador ranqueado ainda.', 'trophy');
        return '<div class="rank-list single">' + entries.slice(0, 10).map(function (entry, idx) {
          var pos = toNumber(entry.rank) !== null ? Math.floor(toNumber(entry.rank)) : idx + 1;
          var name = entry.name ? String(entry.name) : 'Jogador';
          return '<div class="rank-row' + (pos >= 1 && pos <= 3 ? ' rank-' + pos : '') + '">' +
            '<span class="rank-pos">' + esc(String(pos)) + '</span>' +
            '<span class="rank-name" title="' + esc(name) + '">' + esc(name) + '</span>' +
            '<span class="rank-value">' + fmt(entry.value) + '</span></div>';
        }).join('') + '</div>';
      }

      var walletDistCard = '<div class="chart-card"><div class="chart-head"><div class="chart-title">' + icon('wallet', 16) + ' Distribuição de carteiras</div></div>' + distHtml + '</div>';
      var topWalletsCard = sectionCard('Top carteiras', 'trophy', rankListHtml(charts.top_wallets, function (v) { return formatCoins(v); }), { count: asArray(charts.top_wallets).length });
      var topPlaytimeCard = sectionCard('Top tempo de jogo', 'clock', rankListHtml(charts.top_playtime, function (v) { return esc(formatDuration(v)); }), { count: asArray(charts.top_playtime).length });

      var salesRows = recentSales.map(function (s) {
        return '<tr><td><strong>' + statusOrDash(s.buyer_name) + '</strong></td>' +
          '<td>' + statusOrDash(s.seller_name) + '</td>' +
          '<td>' + itemCell(s.item_name, null) + '</td>' +
          '<td class="num">' + esc(formatNumber(s.qty)) + '</td>' +
          '<td class="num">' + formatCoins(s.total) + '</td>' +
          '<td class="nowrap">' + esc(formatDate(s.created_at)) + '</td></tr>';
      }).join('');
      var recentSalesHtml = recentSales.length
        ? tableWrap('<thead><tr><th>Comprador</th><th>Vendedor</th><th>Item</th><th class="num">Qtd.</th><th class="num">Total</th><th>Data</th></tr></thead><tbody>' + salesRows + '</tbody>')
        : emptyState('Nenhuma venda recente', 'As últimas vendas da loja aparecerão aqui.', 'shop');

      var auditRows = recentAudit.map(function (a) {
        return '<tr><td class="nowrap">' + esc(formatDate(a.at)) + '</td>' +
          '<td>' + statusOrDash(a.source) + '</td>' +
          '<td>' + statusOrDash(a.entity) + '</td>' +
          '<td>' + badge(a.op ? String(a.op) : '—', 'muted') + '</td>' +
          '<td class="mono break-word">' + statusOrDash(a.row_key) + '</td>' +
          '<td>' + statusOrDash(a.actor_name) + '</td></tr>';
      }).join('');
      var recentAuditHtml = recentAudit.length
        ? tableWrap('<thead><tr><th>Data</th><th>Fonte</th><th>Entidade</th><th>Op</th><th>Row key</th><th>Ator</th></tr></thead><tbody>' + auditRows + '</tbody>', true)
        : emptyState('Nenhuma ação registrada', 'As ações administrativas recentes aparecerão aqui.', 'history');

      ctx.contentEl.innerHTML =
        '<div class="section-card"><div class="section-card-head"><div class="section-card-title">' + icon('dashboard', 17) + 'Métricas do servidor</div><span class="badge badge-gold">' + icon('refresh', 11) + ' Tempo real</span></div>' + metricsHtml + '</div>' +
        chartHtml +
        '<div class="admin-split">' + walletDistCard + topWalletsCard + '</div>' +
        '<div class="admin-split">' + topPlaytimeCard + recentAuditCard(recentAuditHtml) + '</div>' +
        sectionCard('Vendas recentes', 'shop', recentSalesHtml, { count: recentSales.length });
      NDS.labelTables(ctx.contentEl);
    });
  };

  function recentAuditCard(bodyHtml) {
    return sectionCard('Auditoria recente', 'history', bodyHtml);
  }

  function formatDateShort(ymd) {
    if (typeof ymd !== 'string' || ymd.length < 10) return '—';
    return ymd.slice(8, 10) + '/' + ymd.slice(5, 7);
  }

  /* ------------------------------------------------------------------------
     Admin: players
     ------------------------------------------------------------------------ */
  async function loadPlayersPage(ctx) {
    var token = ctx.token;
    NDS.setLoading(ctx.contentEl);
    var qs = 'q=' + encodeURIComponent(playersState.q) + '&limit=' + playersState.limit + '&offset=' + playersState.offset;
    try {
      var data = await api('/api/portal/admin/players?' + qs);
      if (token !== NDS.state.renderToken || !ctx.contentEl.isConnected) return;
      var d = data && typeof data === 'object' ? data : {};
      var players = asArray(d.players).filter(function (p) { return p && typeof p === 'object'; });
      var total = toNumber(d.total);
      if (total === null) total = players.length;
      playersState.total = total;

      var rows = players.map(function (p) {
        var uuid = p.uuid ? String(p.uuid) : '';
        var name = p.name ? String(p.name) : 'Jogador';
        var prof = p.main_prof ? professionLabel(p.main_prof) + (p.main_level !== null && p.main_level !== undefined ? ' · nível ' + formatNumber(p.main_level) : '') : '—';
        return '<tr>' +
          '<td><strong>' + esc(name) + '</strong>' +
          '<span class="cell-sub mono">' + esc(uuid) + '</span></td>' +
          '<td class="num">' + formatCoins(p.balance) + '</td>' +
          '<td class="num">' + esc(formatDuration(p.play_seconds)) + '</td>' +
          '<td>' + esc(prof) + '</td>' +
          '<td class="num">' + esc(formatNumber(p.mobs_killed)) + '</td>' +
          '<td class="num">' + esc(formatNumber(p.blocks_mined)) + '</td>' +
          '<td>' + statusOrDash(p.guild_name) + '</td>' +
          '<td><div class="table-actions"><button type="button" class="btn btn-outline btn-sm" data-adjust-uuid="' + esc(uuid) + '" data-adjust-name="' + esc(name) + '" data-adjust-balance="' + esc(p.balance === null || p.balance === undefined ? '' : String(p.balance)) + '">' + icon('wallet', 14) + ' Ajustar</button></div></td>' +
          '</tr>';
      }).join('');

      var start = total === 0 ? 0 : playersState.offset + 1;
      var end = playersState.offset + players.length;
      var from = players.length ? start : 0;
      var pagination = '<div class="pagination"><span>' + (total > 0 ? 'Mostrando ' + esc(formatNumber(from)) + '–' + esc(formatNumber(end)) + ' de ' + esc(formatNumber(total)) + ' jogador' + (total === 1 ? '' : 'es') : 'Nenhum jogador encontrado') + '</span>' +
        '<div class="page-actions">' +
        '<button type="button" class="btn btn-outline btn-sm" data-page="prev"' + (playersState.offset <= 0 ? ' disabled' : '') + '>' + icon('arrow-left', 14) + ' Anterior</button>' +
        '<button type="button" class="btn btn-outline btn-sm" data-page="next"' + (playersState.offset + playersState.limit >= total && players.length > 0 ? ' disabled' : (players.length === 0 ? ' disabled' : '')) + '>Próxima ' + icon('arrow-right', 14) + '</button>' +
        '</div></div>';

      var tableHtml = players.length
        ? tableWrap('<thead><tr><th>Jogador</th><th class="num">Saldo</th><th class="num">Tempo de jogo</th><th>Profissão</th><th class="num">Mobs</th><th class="num">Blocos</th><th>Guilda</th><th></th></tr></thead><tbody>' + rows + '</tbody>') + pagination
        : emptyState('Nenhum jogador encontrado', playersState.q ? 'Nenhum resultado para "' + playersState.q + '". Tente outro nome.' : 'Ainda não há jogadores registrados nas carteiras, estatísticas ou profissões.', 'users');

      ctx.contentEl.innerHTML =
        '<section class="section-card">' +
        '<div class="section-card-head"><div class="section-card-title">' + icon('users', 17) + 'Jogadores<span class="count">' + esc(formatNumber(total)) + '</span></div></div>' +
        '<form class="toolbar" id="player-search-form">' +
        '<div class="search-box">' + icon('search', 16) + '<input class="input" type="search" id="player-search" placeholder="Buscar por nome..." value="' + esc(playersState.q) + '" aria-label="Buscar jogador por nome" autocomplete="off"></div>' +
        '<button type="submit" class="btn btn-primary btn-sm">' + icon('search', 15) + ' Buscar</button>' +
        (playersState.q ? '<button type="button" class="btn btn-ghost btn-sm" id="player-search-clear">Limpar</button>' : '') +
        '</form>' +
        tableHtml +
        '</section>';
      NDS.labelTables(ctx.contentEl);

      var form = ctx.contentEl.querySelector('#player-search-form');
      if (form) {
        form.addEventListener('submit', function (e) {
          e.preventDefault();
          var input = ctx.contentEl.querySelector('#player-search');
          playersState.q = input ? input.value.trim() : '';
          playersState.offset = 0;
          loadPlayersPage(ctx);
        });
      }
      var clearBtn = ctx.contentEl.querySelector('#player-search-clear');
      if (clearBtn) {
        clearBtn.addEventListener('click', function () {
          playersState.q = '';
          playersState.offset = 0;
          loadPlayersPage(ctx);
        });
      }
      var prev = ctx.contentEl.querySelector('[data-page="prev"]');
      if (prev) prev.addEventListener('click', function () {
        if (playersState.offset <= 0) return;
        playersState.offset = Math.max(0, playersState.offset - playersState.limit);
        loadPlayersPage(ctx);
      });
      var next = ctx.contentEl.querySelector('[data-page="next"]');
      if (next) next.addEventListener('click', function () {
        if (next.disabled) return;
        playersState.offset += playersState.limit;
        loadPlayersPage(ctx);
      });
      ctx.contentEl.querySelectorAll('[data-adjust-uuid]').forEach(function (btn) {
        btn.addEventListener('click', function () {
          var uuid = btn.getAttribute('data-adjust-uuid') || '';
          var name = btn.getAttribute('data-adjust-name') || 'Jogador';
          var balanceRaw = btn.getAttribute('data-adjust-balance');
          var balance = toNumber(balanceRaw);
          if (!uuid) return;
          openWalletModal(ctx, { uuid: uuid, name: name, balance: balance });
        });
      });
    } catch (err) {
      if (token !== NDS.state.renderToken) return;
      if (NDS.handleGuardedError(err)) return;
      NDS.renderError(ctx.contentEl, (err && err.message) || 'Erro ao carregar jogadores.', function () { ctx.reload(); }, err && err.status === 403 ? 'Acesso negado' : 'Não foi possível carregar');
    }
  }

  NDS.adminLoaders.players = function (ctx) {
    return loadPlayersPage(ctx);
  };

  function openWalletModal(ctx, player) {
    var body = document.createElement('div');
    body.innerHTML =
      '<div class="info-banner">' + icon('user', 16) + '<div class="flex-1"><strong>' + esc(player.name) + '</strong><br>' +
      '<span class="mono text-xs break-word">' + esc(player.uuid) + '</span><br>Saldo atual: ' + formatCoins(player.balance) + '</div></div>' +
      '<form id="wallet-adjust-form" novalidate>' +
      '<div class="field"><label class="label" for="wallet-amount">Valor do ajuste (NDSCoins) <span class="req">*</span></label>' +
      '<input class="input" id="wallet-amount" type="number" step="1" inputmode="numeric" placeholder="Ex.: 100 ou -50" required autofocus>' +
      '<p class="hint">Valores positivos creditam e negativos debitam. Máximo de 1.000.000 em valor absoluto.</p></div>' +
      '<div class="field"><label class="label" for="wallet-reason">Motivo <span class="req">*</span></label>' +
      '<input class="input" id="wallet-reason" type="text" maxlength="200" placeholder="Ex.: Bônus de evento, correção de compra..." required>' +
      '<p class="hint">Obrigatório, até 200 caracteres. O ajuste fica registrado na auditoria.</p></div>' +
      '</form>';

    var cancelBtn = document.createElement('button');
    cancelBtn.type = 'button';
    cancelBtn.className = 'btn btn-outline';
    cancelBtn.textContent = 'Cancelar';

    var submitBtn = document.createElement('button');
    submitBtn.type = 'button';
    submitBtn.className = 'btn btn-primary';
    var submitDefault = icon('wallet', 16) + ' Aplicar ajuste';
    submitBtn.innerHTML = submitDefault;

    var ctrl = NDS.openModal({
      title: 'Ajustar carteira',
      iconName: 'wallet',
      body: body,
      footer: [cancelBtn, submitBtn]
    });
    if (!ctrl) return;

    cancelBtn.addEventListener('click', function () { ctrl.close(); });

    var form = body.querySelector('#wallet-adjust-form');
    var amountInput = body.querySelector('#wallet-amount');
    var reasonInput = body.querySelector('#wallet-reason');

    async function submitAdjustment() {
      ctrl.setError('');
      var rawAmount = amountInput.value.trim();
      var amount = Number(rawAmount);
      var reason = reasonInput.value.trim();
      if (!rawAmount || !Number.isFinite(amount)) {
        ctrl.setError('Informe um valor numérico para o ajuste.');
        amountInput.focus();
        return;
      }
      if (!Number.isInteger(amount)) {
        ctrl.setError('O valor do ajuste deve ser um número inteiro de NDSCoins.');
        amountInput.focus();
        return;
      }
      if (amount === 0) {
        ctrl.setError('O valor do ajuste não pode ser zero.');
        amountInput.focus();
        return;
      }
      if (Math.abs(amount) > 1000000) {
        ctrl.setError('O valor absoluto do ajuste não pode ultrapassar 1.000.000 NDSCoins.');
        amountInput.focus();
        return;
      }
      if (!reason) {
        ctrl.setError('Informe o motivo do ajuste.');
        reasonInput.focus();
        return;
      }
      if (reason.length > 200) {
        ctrl.setError('O motivo deve ter no máximo 200 caracteres.');
        reasonInput.focus();
        return;
      }
      NDS.setButtonBusy(submitBtn, true, 'Aplicando...', submitDefault);
      try {
        var res = await api('/api/portal/admin/players/' + encodeURIComponent(player.uuid) + '/wallet', {
          method: 'POST',
          body: { amount: amount, reason: reason }
        });
        var newBalance = res && res.balance !== undefined ? res.balance : null;
        toast('Carteira de ' + player.name + ' ajustada. Novo saldo: ' + formatCoinsPlain(newBalance) + '.', 'success');
        ctrl.close();
        if (ctx.token === NDS.state.renderToken) loadPlayersPage(ctx);
      } catch (err) {
        NDS.setButtonBusy(submitBtn, false, '', submitDefault);
        if (NDS.handleGuardedError(err)) {
          ctrl.close();
          return;
        }
        ctrl.setError((err && err.message) || 'Não foi possível ajustar a carteira.');
      }
    }

    if (form) {
      form.addEventListener('submit', function (e) {
        e.preventDefault();
        submitAdjustment();
      });
    }
    submitBtn.addEventListener('click', submitAdjustment);
  }

  /* ------------------------------------------------------------------------
     Admin: polls
     ------------------------------------------------------------------------ */
  NDS.adminLoaders.polls = function (ctx) {
    return NDS.loadTab(ctx, function () {
      return api('/api/portal/admin/polls');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var polls = asArray(d.polls).filter(function (p) { return p && typeof p === 'object' && p.slug; });

      ctx.contentEl.innerHTML =
        '<section class="section-card">' +
        '<div class="section-card-head"><div class="section-card-title">' + icon('plus', 17) + 'Criar enquete</div></div>' +
        '<div id="poll-create-error"></div>' +
        '<form id="poll-create-form" novalidate>' +
        '<div class="form-row">' +
        '<div class="field"><label class="label" for="poll-title">Título <span class="req">*</span></label>' +
        '<input class="input" id="poll-title" type="text" maxlength="80" placeholder="Ex.: Qual deve ser o próximo evento?" required autocomplete="off">' +
        '<p class="hint">De 1 a 80 caracteres.</p></div>' +
        '<div class="field"><label class="label" for="poll-ends">Encerramento (opcional)</label>' +
        '<input class="input" id="poll-ends" type="datetime-local">' +
        '<p class="hint">Deixe vazio para não ter prazo definido.</p></div>' +
        '</div>' +
        '<div class="field"><label class="checkbox-row"><input type="checkbox" id="poll-hide"> Ocultar resultados até o encerramento (suspense)</label></div>' +
        '<div class="field"><label class="label">Opções <span class="req">*</span></label>' +
        '<div class="option-inputs" id="poll-option-inputs"></div>' +
        '<div><button type="button" class="btn btn-outline btn-sm" id="poll-add-option">' + icon('plus', 14) + ' Adicionar opção</button></div>' +
        '<p class="hint">Mínimo de 2 opções, máximo de 60 caracteres cada, sem títulos duplicados.</p></div>' +
        '<div class="form-actions"><button type="submit" class="btn btn-primary" id="poll-create-submit">' + icon('poll', 16) + ' Criar enquete</button></div>' +
        '</form>' +
        '</section>' +
        '<div id="admin-polls-list"></div>';

      var createErrorSlot = ctx.contentEl.querySelector('#poll-create-error');
      var createForm = ctx.contentEl.querySelector('#poll-create-form');
      var optionsContainer = ctx.contentEl.querySelector('#poll-option-inputs');
      var addOptionBtn = ctx.contentEl.querySelector('#poll-add-option');
      var createSubmit = ctx.contentEl.querySelector('#poll-create-submit');
      var createDefault = createSubmit ? createSubmit.innerHTML : '';
      var listEl = ctx.contentEl.querySelector('#admin-polls-list');

      function showCreateError(msg) {
        if (!createErrorSlot) return;
        createErrorSlot.innerHTML = msg
          ? '<div class="error-banner" role="alert">' + icon('alert', 16) + '<span>' + esc(msg) + '</span></div>'
          : '';
      }

      function updateOptionRows() {
        if (!optionsContainer) return;
        var rows = optionsContainer.querySelectorAll('.option-input-row');
        rows.forEach(function (row, idx) {
          var input = row.querySelector('[data-option-input]');
          if (input) {
            input.placeholder = 'Opção ' + (idx + 1);
            input.setAttribute('aria-label', 'Opção ' + (idx + 1));
          }
          var rm = row.querySelector('[data-remove-option-row]');
          if (rm) rm.disabled = rows.length <= 2;
        });
      }

      function addOptionRow(value) {
        if (!optionsContainer) return;
        var row = document.createElement('div');
        row.className = 'option-input-row';
        row.innerHTML = '<input class="input" type="text" maxlength="60" data-option-input autocomplete="off">' +
          '<button type="button" class="btn btn-ghost btn-icon btn-sm" data-remove-option-row aria-label="Remover opção" title="Remover opção">' + icon('trash', 15) + '</button>';
        var input = row.querySelector('input');
        input.value = value || '';
        optionsContainer.appendChild(row);
        updateOptionRows();
      }

      if (optionsContainer) {
        addOptionRow('');
        addOptionRow('');
        if (addOptionBtn) {
          addOptionBtn.addEventListener('click', function () {
            if (optionsContainer.querySelectorAll('.option-input-row').length >= 12) {
              showCreateError('Limite de 12 opções por enquete.');
              return;
            }
            showCreateError('');
            addOptionRow('');
            var inputs = optionsContainer.querySelectorAll('[data-option-input]');
            if (inputs.length) inputs[inputs.length - 1].focus();
          });
        }
        optionsContainer.addEventListener('click', function (e) {
          var btn = e.target.closest('[data-remove-option-row]');
          if (!btn) return;
          var rows = optionsContainer.querySelectorAll('.option-input-row');
          if (rows.length <= 2) return;
          var row = btn.closest('.option-input-row');
          if (row) row.remove();
          updateOptionRows();
        });
      }

      if (createForm) {
        createForm.addEventListener('submit', async function (e) {
          e.preventDefault();
          showCreateError('');
          var titleInput = ctx.contentEl.querySelector('#poll-title');
          var hideInput = ctx.contentEl.querySelector('#poll-hide');
          var endsInput = ctx.contentEl.querySelector('#poll-ends');
          if (!titleInput) return;
          var title = titleInput.value.trim();
          if (title.length < 1 || title.length > 80) {
            showCreateError('O título deve ter entre 1 e 80 caracteres.');
            titleInput.focus();
            return;
          }
          var optionInputs = Array.prototype.slice.call(optionsContainer ? optionsContainer.querySelectorAll('[data-option-input]') : []);
          var options = optionInputs.map(function (inp) { return inp.value.trim(); });
          if (options.length < 2) {
            showCreateError('Informe pelo menos 2 opções.');
            return;
          }
          if (options.some(function (o) { return o.length < 1 || o.length > 60; })) {
            showCreateError('Cada opção deve ter entre 1 e 60 caracteres. Preencha todas ou remova linhas vazias.');
            return;
          }
          var seen = {};
          for (var i = 0; i < options.length; i++) {
            var key = options[i].toLowerCase();
            if (seen[key]) {
              showCreateError('As opções não podem se repetir: "' + options[i] + '".');
              return;
            }
            seen[key] = true;
          }
          var endsAt = null;
          if (endsInput && endsInput.value) {
            var parsed = new Date(endsInput.value);
            if (isNaN(parsed.getTime())) {
              showCreateError('Informe uma data/hora de encerramento válida.');
              endsInput.focus();
              return;
            }
            endsAt = parsed.toISOString();
          }
          var payload = {
            title: title,
            hide_results: hideInput ? !!hideInput.checked : false,
            ends_at: endsAt,
            options: options
          };
          NDS.setButtonBusy(createSubmit, true, 'Criando...', createDefault);
          try {
            var res = await api('/api/portal/admin/polls', { method: 'POST', body: payload });
            if (ctx.token !== NDS.state.renderToken) return;
            var created = res && res.poll && typeof res.poll === 'object' ? res.poll : null;
            if (created && created.slug) polls.unshift(created);
            else await reloadPolls();
            if (createForm) {
              createForm.reset();
              if (optionsContainer) {
                optionsContainer.querySelectorAll('.option-input-row').forEach(function (r) { r.remove(); });
                addOptionRow('');
                addOptionRow('');
              }
            }
            if (createSubmit) NDS.setButtonBusy(createSubmit, false, '', createDefault);
            paintList();
            toast('Enquete criada com sucesso.', 'success');
          } catch (err) {
            if (ctx.token !== NDS.state.renderToken) return;
            if (createSubmit) NDS.setButtonBusy(createSubmit, false, '', createDefault);
            if (NDS.handleGuardedError(err)) return;
            showCreateError((err && err.message) || 'Não foi possível criar a enquete.');
          }
        });
      }

      async function reloadPolls() {
        var data2 = await api('/api/portal/admin/polls');
        polls.length = 0;
        asArray(data2 && data2.polls).filter(function (p) { return p && typeof p === 'object' && p.slug; }).forEach(function (p) { polls.push(p); });
      }

      function pollCardHTML(poll, index) {
        var slug = String(poll.slug);
        var options = asArray(poll.options).filter(function (o) { return o && typeof o === 'object' && o.id; });
        var hidden = poll.hide_results === true;
        var ended = poll.ended === true;
        var endsValue = NDS.formatDateTimeInput ? NDS.formatDateTimeInput(poll.ends_at) : '';
        var owner = poll.owner_name ? String(poll.owner_name) : (poll.owner_uuid ? String(poll.owner_uuid) : '—');

        var optionsHtml = options.map(function (opt) {
          var votes = toNumber(opt.votes);
          var voters = Array.isArray(opt.voters) ? opt.voters : (Array.isArray(opt.voter_names) ? opt.voter_names : []);
          var votersHtml = voters.length
            ? '<div class="voters">Eleitores: ' + esc(voters.map(function (v) { return typeof v === 'string' ? v : (v && v.name ? String(v.name) : String(v)); }).join(', ')) + '</div>'
            : '';
          return '<div class="option-edit-row">' +
            '<span class="opt-label">' + esc(opt.label || 'Opção') + '</span>' +
            (votes !== null ? '<span class="poll-votes">' + esc(formatNumber(votes)) + ' ' + (votes === 1 ? 'voto' : 'votos') + '</span>' : '<span class="poll-votes">—</span>') +
            '<button type="button" class="btn btn-danger btn-sm" data-poll-action="delete-option" data-poll-slug="' + esc(slug) + '" data-option-id="' + esc(String(opt.id)) + '" title="Remover opção">' + icon('trash', 13) + ' Remover</button>' +
            '</div>' + votersHtml;
        }).join('');

        var statusBadges =
          (ended ? badge('Encerrada', 'muted') : badge('Em andamento', 'ok')) +
          (hidden ? badge('Suspense', 'gold') : badge('Resultados visíveis', 'info'));

        return '<article class="poll-card" data-poll-card="' + esc(slug) + '">' +
          '<div class="poll-head">' +
          '<div><h3 class="poll-title">' + esc(poll.title || 'Enquete') + '</h3>' +
          '<div class="poll-meta"><span class="mono">' + esc(slug) + '</span><span class="dot-sep">•</span><span>Dono: ' + esc(owner) + '</span>' +
          (poll.ends_at ? '<span class="dot-sep">•</span><span>' + (ended ? 'Encerrada em ' : 'Encerra em ') + esc(formatDate(poll.ends_at)) + '</span>' : '<span class="dot-sep">•</span><span>Sem prazo</span>') +
          '</div></div>' +
          '<div class="row-wrap">' + statusBadges + '</div>' +
          '</div>' +
          '<div class="poll-options">' + (optionsHtml || '<p class="text-small text-muted mb-0">Nenhuma opção cadastrada.</p>') + '</div>' +
          '<div class="poll-admin">' +
          '<div class="inline-error" data-poll-error="' + esc(slug) + '"></div>' +
          '<div class="poll-admin-grid">' +
          '<div class="field"><label class="label" for="poll-title-' + index + '">Editar título</label>' +
          '<div class="input-group"><input class="input input-sm" id="poll-title-' + index + '" type="text" maxlength="80" value="' + esc(poll.title || '') + '" data-poll-title-input>' +
          '<button type="button" class="btn btn-outline btn-sm" data-poll-action="save-title" data-poll-slug="' + esc(slug) + '">' + icon('edit', 13) + ' Salvar</button></div></div>' +
          '<div class="field"><label class="label">Visibilidade dos resultados</label>' +
          '<div><button type="button" class="btn btn-outline btn-sm" data-poll-action="toggle-hide" data-poll-slug="' + esc(slug) + '">' + icon('lock', 13) + ' ' + (hidden ? 'Mostrar resultados' : 'Ocultar resultados (suspense)') + '</button></div></div>' +
          '<div class="field"><label class="label" for="poll-ends-' + index + '">Prazo de encerramento</label>' +
          '<div class="input-group"><input class="input input-sm" id="poll-ends-' + index + '" type="datetime-local" value="' + esc(endsValue) + '" data-poll-ends-input>' +
          '<button type="button" class="btn btn-outline btn-sm" data-poll-action="save-ends" data-poll-slug="' + esc(slug) + '">Salvar</button>' +
          '<button type="button" class="btn btn-ghost btn-sm" data-poll-action="clear-ends" data-poll-slug="' + esc(slug) + '"' + (poll.ends_at ? '' : ' disabled') + '>Limpar</button></div></div>' +
          '</div>' +
          '<div class="poll-admin-grid">' +
          '<div class="field"><label class="label" for="poll-add-opt-' + index + '">Adicionar opção</label>' +
          '<div class="input-group"><input class="input input-sm" id="poll-add-opt-' + index + '" type="text" maxlength="60" placeholder="Nova opção" data-poll-add-input>' +
          '<button type="button" class="btn btn-outline btn-sm" data-poll-action="add-option" data-poll-slug="' + esc(slug) + '">' + icon('plus', 13) + ' Adicionar</button></div></div>' +
          '<div class="field"><label class="label">Status</label>' +
          '<div class="row-wrap"><button type="button" class="btn btn-outline btn-sm" data-poll-action="close" data-poll-slug="' + esc(slug) + '"' + (ended ? ' disabled' : '') + '>' + icon('check', 13) + ' Encerrar enquete</button>' +
          '<button type="button" class="btn btn-danger btn-sm" data-poll-action="delete" data-poll-slug="' + esc(slug) + '">' + icon('trash', 13) + ' Excluir enquete</button></div></div>' +
          '</div>' +
          '</div>' +
          '</article>';
      }

      function paintList() {
        if (!listEl) return;
        listEl.innerHTML = polls.length
          ? '<div class="stack">' + polls.map(pollCardHTML).join('') + '</div>'
          : '<section class="section-card">' + emptyState('Nenhuma enquete cadastrada', 'Crie a primeira enquete no formulário acima.', 'poll') + '</section>';
      }

      function setCardError(slug, message) {
        if (!listEl) return;
        var nodes = listEl.querySelectorAll('[data-poll-error]');
        for (var i = 0; i < nodes.length; i++) {
          if (nodes[i].getAttribute('data-poll-error') === String(slug)) {
            nodes[i].textContent = message || '';
            break;
          }
        }
      }

      function findPoll(slug) {
        for (var i = 0; i < polls.length; i++) {
          if (String(polls[i].slug) === String(slug)) return polls[i];
        }
        return null;
      }

      function replacePoll(oldSlug, updated) {
        if (!updated || typeof updated !== 'object') return false;
        var idx = -1;
        for (var i = 0; i < polls.length; i++) {
          if (String(polls[i].slug) === String(oldSlug)) { idx = i; break; }
        }
        if (idx >= 0) polls[idx] = updated;
        else if (updated.slug) polls.unshift(updated);
        return true;
      }

      async function handlePollAction(action, btn) {
        var slug = btn.getAttribute('data-poll-slug') || '';
        var poll = findPoll(slug);
        if (!slug || !poll) {
          toast('Enquete não encontrada. Recarregando...', 'error');
          ctx.reload();
          return;
        }
        var card = btn.closest('.poll-card');
        setCardError(slug, '');

        if (action === 'delete') {
          var okDel = await NDS.confirmDialog({
            title: 'Excluir enquete',
            message: 'Excluir a enquete "' + (poll.title || slug) + '"? Todos os votos associados serão removidos. Esta ação não pode ser desfeita.',
            confirmLabel: 'Excluir enquete',
            danger: true
          });
          if (!okDel) return;
          btn.disabled = true;
          try {
            await api('/api/portal/admin/polls/' + encodeURIComponent(slug), { method: 'DELETE' });
            if (ctx.token !== NDS.state.renderToken) return;
            for (var i = polls.length - 1; i >= 0; i--) {
              if (String(polls[i].slug) === String(slug)) polls.splice(i, 1);
            }
            paintList();
            toast('Enquete excluída.', 'success');
          } catch (err) {
            btn.disabled = false;
            if (ctx.token !== NDS.state.renderToken) return;
            if (!guardedToast(err)) setCardError(slug, (err && err.message) || 'Não foi possível excluir a enquete.');
          }
          return;
        }

        var payload = null;
        if (action === 'save-title') {
          var titleInput = card ? card.querySelector('[data-poll-title-input]') : null;
          var title = titleInput ? titleInput.value.trim() : '';
          if (title.length < 1 || title.length > 80) {
            setCardError(slug, 'O título deve ter entre 1 e 80 caracteres.');
            if (titleInput) titleInput.focus();
            return;
          }
          payload = { title: title };
        } else if (action === 'toggle-hide') {
          payload = { hide_results: poll.hide_results !== true };
        } else if (action === 'save-ends') {
          var endsInput = card ? card.querySelector('[data-poll-ends-input]') : null;
          var raw = endsInput ? endsInput.value : '';
          if (!raw) {
            setCardError(slug, 'Informe uma data/hora de encerramento ou use "Limpar" para remover o prazo.');
            if (endsInput) endsInput.focus();
            return;
          }
          var parsed = new Date(raw);
          if (isNaN(parsed.getTime())) {
            setCardError(slug, 'Data/hora de encerramento inválida.');
            if (endsInput) endsInput.focus();
            return;
          }
          payload = { ends_at: parsed.toISOString() };
        } else if (action === 'clear-ends') {
          payload = { ends_at: null };
        } else if (action === 'add-option') {
          var addInput = card ? card.querySelector('[data-poll-add-input]') : null;
          var label = addInput ? addInput.value.trim() : '';
          if (label.length < 1 || label.length > 60) {
            setCardError(slug, 'A nova opção deve ter entre 1 e 60 caracteres.');
            if (addInput) addInput.focus();
            return;
          }
          var existing = asArray(poll.options).some(function (o) { return o && String(o.label || '').trim().toLowerCase() === label.toLowerCase(); });
          if (existing) {
            setCardError(slug, 'Já existe uma opção com esse texto.');
            if (addInput) addInput.focus();
            return;
          }
          payload = { add_options: [label] };
        } else if (action === 'close') {
          if (poll.ended) return;
          var okClose = await NDS.confirmDialog({
            title: 'Encerrar enquete',
            message: 'Encerrar a enquete "' + (poll.title || slug) + '"? Depois de encerrada, os jogadores não poderão mais votar.',
            confirmLabel: 'Encerrar enquete',
            danger: false
          });
          if (!okClose) return;
          payload = { close: true };
        } else {
          return;
        }

        btn.disabled = true;
        try {
          var res = await api('/api/portal/admin/polls/' + encodeURIComponent(slug), { method: 'PUT', body: payload });
          if (ctx.token !== NDS.state.renderToken) return;
          var updated = res && res.poll && typeof res.poll === 'object' ? res.poll : null;
          if (!replacePoll(slug, updated)) {
            await reloadPolls();
          }
          paintList();
          var msg = action === 'save-title' ? 'Título atualizado.'
            : action === 'toggle-hide' ? (payload.hide_results ? 'Resultados ocultados.' : 'Resultados visíveis.')
            : action === 'save-ends' ? 'Prazo atualizado.'
            : action === 'clear-ends' ? 'Prazo removido.'
            : action === 'add-option' ? 'Opção adicionada.'
            : 'Enquete encerrada.';
          toast(msg, 'success');
        } catch (err) {
          btn.disabled = false;
          if (ctx.token !== NDS.state.renderToken) return;
          if (!guardedToast(err)) setCardError(slug, (err && err.message) || 'Não foi possível concluir a ação.');
          if (err && err.status === 404) ctx.reload();
        }
      }

      if (listEl) {
        listEl.addEventListener('click', function (e) {
          var btn = e.target.closest('[data-poll-action]');
          if (!btn || btn.disabled) return;
          var action = btn.getAttribute('data-poll-action');
          var slug = btn.getAttribute('data-poll-slug') || '';
          if (action === 'delete-option') {
            var optionId = btn.getAttribute('data-option-id') || '';
            var poll = findPoll(slug);
            var option = poll && asArray(poll.options).filter(function (o) { return o && String(o.id) === String(optionId); })[0];
            (async function () {
              var ok = await NDS.confirmDialog({
                title: 'Remover opção',
                message: 'Remover a opção "' + (option && option.label ? option.label : optionId) + '" da enquete? Os votos registrados nela podem ser perdidos.',
                confirmLabel: 'Remover opção',
                danger: true
              });
              if (!ok) return;
              btn.disabled = true;
              try {
                var res = await api('/api/portal/admin/polls/' + encodeURIComponent(slug), { method: 'PUT', body: { delete_options: [optionId] } });
                if (ctx.token !== NDS.state.renderToken) return;
                var updated = res && res.poll && typeof res.poll === 'object' ? res.poll : null;
                if (!replacePoll(slug, updated)) await reloadPolls();
                paintList();
                toast('Opção removida.', 'success');
              } catch (err) {
                btn.disabled = false;
                if (ctx.token !== NDS.state.renderToken) return;
                if (!guardedToast(err)) setCardError(slug, (err && err.message) || 'Não foi possível remover a opção.');
              }
            })();
            return;
          }
          handlePollAction(action, btn);
        });
      }

      paintList();
    });
  };

  /* ------------------------------------------------------------------------
     Admin: notices
     ------------------------------------------------------------------------ */
  NDS.adminLoaders.notices = function (ctx) {
    return NDS.loadTab(ctx, function () {
      return api('/api/portal/admin/notices?limit=100');
    }, function (data) {
      var notices = asArray(data && data.notices).filter(function (n) { return n && typeof n === 'object'; });

      ctx.contentEl.innerHTML =
        '<section class="section-card">' +
        '<div class="section-card-head"><div class="section-card-title">' + icon('megaphone', 17) + 'Criar aviso</div></div>' +
        '<div id="notice-create-error"></div>' +
        '<form id="notice-create-form" novalidate>' +
        '<div class="field"><label class="label" for="notice-text">Texto do aviso <span class="req">*</span></label>' +
        '<textarea class="textarea" id="notice-text" placeholder="Escreva o comunicado que os jogadores verão no portal e no jogo..." required></textarea></div>' +
        '<div class="field"><label class="label" for="notice-target">Jogador destino (opcional)</label>' +
        '<input class="input" id="notice-target" type="text" maxlength="32" placeholder="Deixe vazio para aviso global" autocomplete="off">' +
        '<p class="hint">Sem destino o aviso é global. Com o nome de um jogador, o aviso é privado e resolvido pelo nome atual da conta.</p></div>' +
        '<div class="form-actions"><button type="submit" class="btn btn-primary" id="notice-create-submit">' + icon('send', 16) + ' Publicar aviso</button></div>' +
        '</form>' +
        '</section>' +
        '<div id="admin-notices-list"></div>';
      NDS.labelTables(ctx.contentEl);

      var form = ctx.contentEl.querySelector('#notice-create-form');
      var errorSlot = ctx.contentEl.querySelector('#notice-create-error');
      var submitBtn = ctx.contentEl.querySelector('#notice-create-submit');
      var submitDefault = submitBtn ? submitBtn.innerHTML : '';
      var listEl = ctx.contentEl.querySelector('#admin-notices-list');

      function showError(msg) {
        if (!errorSlot) return;
        errorSlot.innerHTML = msg ? '<div class="error-banner" role="alert">' + icon('alert', 16) + '<span>' + esc(msg) + '</span></div>' : '';
      }

      function paintList() {
        if (!listEl) return;
        var rows = notices.map(function (n) {
          var targetLabel = n.target_name ? badge('Para: ' + String(n.target_name), 'info') : (n.target_uuid ? badge('Para: ' + String(n.target_uuid), 'info') : badge('Global', 'gold'));
          return '<tr>' +
            '<td><span class="notice-text">' + esc(n.text || '') + '</span></td>' +
            '<td>' + targetLabel + '</td>' +
            '<td>' + statusOrDash(n.author_name) + '</td>' +
            '<td class="nowrap">' + esc(formatDate(n.created_at)) + '</td>' +
            '<td><div class="table-actions"><button type="button" class="btn btn-danger btn-sm" data-notice-delete="' + esc(String(n.id)) + '">' + icon('trash', 13) + ' Excluir</button></div></td>' +
            '</tr>';
        }).join('');
        listEl.innerHTML = '<section class="section-card"><div class="section-card-head"><div class="section-card-title">' + icon('megaphone', 17) + 'Avisos publicados<span class="count">' + esc(formatNumber(notices.length)) + '</span></div></div>' +
          (notices.length
            ? tableWrap('<thead><tr><th>Aviso</th><th>Destino</th><th>Autor</th><th>Publicado em</th><th></th></tr></thead><tbody>' + rows + '</tbody>')
            : emptyState('Nenhum aviso publicado', 'Publique um aviso global ou direcionado usando o formulário acima.', 'megaphone')) +
          '</section>';
        NDS.labelTables(listEl);
      }

      if (listEl) {
        listEl.addEventListener('click', async function (e) {
          var btn = e.target.closest('[data-notice-delete]');
          if (!btn || btn.disabled) return;
          var id = btn.getAttribute('data-notice-delete');
          if (!id) return;
          var ok = await NDS.confirmDialog({
            title: 'Excluir aviso',
            message: 'Excluir este aviso permanentemente? Ele deixará de aparecer para os jogadores.',
            confirmLabel: 'Excluir aviso',
            danger: true
          });
          if (!ok) return;
          btn.disabled = true;
          try {
            await api('/api/portal/admin/notices/' + encodeURIComponent(id), { method: 'DELETE' });
            if (ctx.token !== NDS.state.renderToken) return;
            for (var i = notices.length - 1; i >= 0; i--) {
              if (String(notices[i].id) === String(id)) notices.splice(i, 1);
            }
            paintList();
            toast('Aviso excluído.', 'success');
          } catch (err) {
            btn.disabled = false;
            if (ctx.token !== NDS.state.renderToken) return;
            if (!NDS.handleGuardedError(err)) toast((err && err.message) || 'Não foi possível excluir o aviso.', 'error');
          }
        });
      }

      if (form) {
        form.addEventListener('submit', async function (e) {
          e.preventDefault();
          showError('');
          var textInput = ctx.contentEl.querySelector('#notice-text');
          var targetInput = ctx.contentEl.querySelector('#notice-target');
          var text = textInput ? textInput.value.trim() : '';
          var target = targetInput ? targetInput.value.trim() : '';
          if (!text) {
            showError('Informe o texto do aviso.');
            if (textInput) textInput.focus();
            return;
          }
          if (target.length > 32) {
            showError('O nome do jogador destino deve ter no máximo 32 caracteres.');
            if (targetInput) targetInput.focus();
            return;
          }
          NDS.setButtonBusy(submitBtn, true, 'Publicando...', submitDefault);
          try {
            var res = await api('/api/portal/admin/notices', {
              method: 'POST',
              body: { text: text, target_uuid: null, target_name: target || null }
            });
            if (ctx.token !== NDS.state.renderToken) return;
            var created = res && res.notice && typeof res.notice === 'object' ? res.notice : null;
            if (created) notices.unshift(created);
            else {
              try {
                var refreshed = await api('/api/portal/admin/notices?limit=100');
                notices.length = 0;
                asArray(refreshed && refreshed.notices).forEach(function (n) { notices.push(n); });
              } catch (e2) { /* keep local list */ }
            }
            if (form) form.reset();
            if (submitBtn) NDS.setButtonBusy(submitBtn, false, '', submitDefault);
            paintList();
            toast('Aviso publicado.', 'success');
          } catch (err) {
            if (ctx.token !== NDS.state.renderToken) return;
            if (submitBtn) NDS.setButtonBusy(submitBtn, false, '', submitDefault);
            if (NDS.handleGuardedError(err)) return;
            showError((err && err.message) || 'Não foi possível publicar o aviso.');
          }
        });
      }

      paintList();
    });
  };

  /* ------------------------------------------------------------------------
     Admin: changelog
     ------------------------------------------------------------------------ */
  NDS.adminLoaders.changelog = function (ctx) {
    return NDS.loadTab(ctx, function () {
      return api('/api/portal/admin/changelog?limit=50');
    }, function (data) {
      var entries = asArray(data && data.entries).filter(function (e) { return e && typeof e === 'object'; });

      ctx.contentEl.innerHTML =
        '<section class="section-card">' +
        '<div class="section-card-head"><div class="section-card-title">' + icon('book', 17) + 'Nova entrada no changelog</div></div>' +
        '<div id="changelog-create-error"></div>' +
        '<form id="changelog-create-form" novalidate>' +
        '<div class="field"><label class="label" for="changelog-title">Título <span class="req">*</span></label>' +
        '<input class="input" id="changelog-title" type="text" placeholder="Ex.: Atualização de inverno" required autocomplete="off"></div>' +
        '<div class="field"><label class="label" for="changelog-body">Descrição <span class="req">*</span></label>' +
        '<textarea class="textarea" id="changelog-body" placeholder="Descreva as novidades, correções e melhorias..." required></textarea></div>' +
        '<div class="form-actions"><button type="submit" class="btn btn-primary" id="changelog-create-submit">' + icon('send', 16) + ' Publicar atualização</button></div>' +
        '</form>' +
        '</section>' +
        '<div id="admin-changelog-list"></div>';

      var form = ctx.contentEl.querySelector('#changelog-create-form');
      var errorSlot = ctx.contentEl.querySelector('#changelog-create-error');
      var submitBtn = ctx.contentEl.querySelector('#changelog-create-submit');
      var submitDefault = submitBtn ? submitBtn.innerHTML : '';
      var listEl = ctx.contentEl.querySelector('#admin-changelog-list');

      function showError(msg) {
        if (!errorSlot) return;
        errorSlot.innerHTML = msg ? '<div class="error-banner" role="alert">' + icon('alert', 16) + '<span>' + esc(msg) + '</span></div>' : '';
      }

      function paintList() {
        if (!listEl) return;
        var body = entries.length
          ? '<div class="timeline">' + entries.map(function (entry) {
            return '<article class="entry-card">' +
              '<div class="entry-head"><h3 class="entry-title">' + esc(entry.title || 'Atualização') + '</h3>' +
              '<div class="row-wrap"><span class="entry-meta">' + icon('clock', 12) + ' ' + esc(formatDate(entry.created_at)) + (entry.author_name ? ' • ' + esc(String(entry.author_name)) : '') + '</span>' +
              '<button type="button" class="btn btn-danger btn-sm" data-changelog-delete="' + esc(String(entry.id)) + '">' + icon('trash', 13) + ' Excluir</button></div></div>' +
              '<p class="entry-body">' + esc(entry.body || '') + '</p>' +
              '</article>';
          }).join('') + '</div>'
          : emptyState('Nenhuma entrada publicada', 'Publique novidades usando o formulário acima.', 'book');
        listEl.innerHTML = '<section class="section-card"><div class="section-card-head"><div class="section-card-title">' + icon('book', 17) + 'Changelog<span class="count">' + esc(formatNumber(entries.length)) + '</span></div></div>' + body + '</section>';
        NDS.labelTables(listEl);
      }

      if (listEl) {
        listEl.addEventListener('click', async function (e) {
          var btn = e.target.closest('[data-changelog-delete]');
          if (!btn || btn.disabled) return;
          var id = btn.getAttribute('data-changelog-delete');
          if (!id) return;
          var ok = await NDS.confirmDialog({
            title: 'Excluir entrada',
            message: 'Excluir esta entrada do changelog permanentemente?',
            confirmLabel: 'Excluir entrada',
            danger: true
          });
          if (!ok) return;
          btn.disabled = true;
          try {
            await api('/api/portal/admin/changelog/' + encodeURIComponent(id), { method: 'DELETE' });
            if (ctx.token !== NDS.state.renderToken) return;
            for (var i = entries.length - 1; i >= 0; i--) {
              if (String(entries[i].id) === String(id)) entries.splice(i, 1);
            }
            paintList();
            toast('Entrada excluída do changelog.', 'success');
          } catch (err) {
            btn.disabled = false;
            if (ctx.token !== NDS.state.renderToken) return;
            if (!NDS.handleGuardedError(err)) toast((err && err.message) || 'Não foi possível excluir a entrada.', 'error');
          }
        });
      }

      if (form) {
        form.addEventListener('submit', async function (e) {
          e.preventDefault();
          showError('');
          var titleInput = ctx.contentEl.querySelector('#changelog-title');
          var bodyInput = ctx.contentEl.querySelector('#changelog-body');
          var title = titleInput ? titleInput.value.trim() : '';
          var bodyText = bodyInput ? bodyInput.value.trim() : '';
          if (!title) {
            showError('Informe o título da atualização.');
            if (titleInput) titleInput.focus();
            return;
          }
          if (!bodyText) {
            showError('Informe a descrição da atualização.');
            if (bodyInput) bodyInput.focus();
            return;
          }
          NDS.setButtonBusy(submitBtn, true, 'Publicando...', submitDefault);
          try {
            var res = await api('/api/portal/admin/changelog', { method: 'POST', body: { title: title, body: bodyText } });
            if (ctx.token !== NDS.state.renderToken) return;
            var created = res && res.entry && typeof res.entry === 'object' ? res.entry : null;
            if (created) entries.unshift(created);
            else {
              try {
                var refreshed = await api('/api/portal/admin/changelog?limit=50');
                entries.length = 0;
                asArray(refreshed && refreshed.entries).forEach(function (en) { entries.push(en); });
              } catch (e2) { /* keep local list */ }
            }
            if (form) form.reset();
            if (submitBtn) NDS.setButtonBusy(submitBtn, false, '', submitDefault);
            paintList();
            toast('Atualização publicada no changelog.', 'success');
          } catch (err) {
            if (ctx.token !== NDS.state.renderToken) return;
            if (submitBtn) NDS.setButtonBusy(submitBtn, false, '', submitDefault);
            if (NDS.handleGuardedError(err)) return;
            showError((err && err.message) || 'Não foi possível publicar a atualização.');
          }
        });
      }

      paintList();
    });
  };

  /* ------------------------------------------------------------------------
     Admin: listings
     ------------------------------------------------------------------------ */
  async function loadListingsPage(ctx) {
    var token = ctx.token;
    NDS.setLoading(ctx.contentEl);
    var qs = 'status=' + encodeURIComponent(listingsState.status) + '&limit=100';
    if (listingsState.q) qs += '&q=' + encodeURIComponent(listingsState.q);
    try {
      var data = await api('/api/portal/admin/listings?' + qs);
      if (token !== NDS.state.renderToken || !ctx.contentEl.isConnected) return;
      var d = data && typeof data === 'object' ? data : {};
      var listings = asArray(d.listings).filter(function (l) { return l && typeof l === 'object'; });
      var total = toNumber(d.total);
      if (total === null) total = listings.length;

      var rows = listings.map(function (l) {
        var removed = l.removed_at !== null && l.removed_at !== undefined && l.removed_at !== '';
        var priceMode = priceModeLabel(l.price_mode);
        return '<tr' + (removed ? ' class="row-highlight"' : '') + '>' +
          '<td class="num">' + esc(l.id === null || l.id === undefined ? '—' : String(l.id)) + '</td>' +
          '<td>' + itemCell(l.item_name, l.material, l.heart_kind ? 'Coração: ' + esc(humanize(l.heart_kind)) : '') + '</td>' +
          '<td><strong>' + statusOrDash(l.seller_name) + '</strong>' + (l.seller_uuid ? '<span class="cell-sub mono">' + esc(String(l.seller_uuid)) + '</span>' : '') + '</td>' +
          '<td class="num">' + esc(formatNumber(l.qty)) + '</td>' +
          '<td class="num">' + formatCoins(l.unit_price) + '</td>' +
          '<td>' + badge(priceMode, /lote/i.test(priceMode) ? 'gold' : 'muted') + '</td>' +
          '<td>' + (removed ? badge('Removido', 'danger') + '<span class="cell-sub">' + esc(formatDate(l.removed_at)) + '</span>' : badge('Ativo', 'ok')) + '</td>' +
          '<td class="nowrap">' + esc(formatDate(l.created_at)) + '</td>' +
          '</tr>';
      }).join('');

      var statuses = [
        ['all', 'Todos'],
        ['live', 'Ativos'],
        ['removed', 'Removidos']
      ];
      var segmented = statuses.map(function (s) {
        var active = listingsState.status === s[0];
        return '<button type="button" class="' + (active ? 'active' : '') + '" data-listing-status="' + esc(s[0]) + '" aria-pressed="' + (active ? 'true' : 'false') + '">' + esc(s[1]) + '</button>';
      }).join('');

      ctx.contentEl.innerHTML =
        '<section class="section-card">' +
        '<div class="section-card-head"><div class="section-card-title">' + icon('shop', 17) + 'Anúncios da loja<span class="count">' + esc(formatNumber(total)) + '</span></div></div>' +
        '<div class="toolbar">' +
        '<div class="segmented" role="group" aria-label="Filtrar por status">' + segmented + '</div>' +
        '<form class="row flex-1" id="listing-search-form" style="gap:8px;min-width:200px">' +
        '<div class="search-box flex-1">' + icon('search', 16) + '<input class="input" type="search" id="listing-search" placeholder="Buscar item ou vendedor..." value="' + esc(listingsState.q) + '" aria-label="Buscar anúncio" autocomplete="off"></div>' +
        '<button type="submit" class="btn btn-primary btn-sm">' + icon('search', 15) + ' Buscar</button>' +
        (listingsState.q ? '<button type="button" class="btn btn-ghost btn-sm" id="listing-search-clear">Limpar</button>' : '') +
        '</form></div>' +
        (listings.length
          ? tableWrap('<thead><tr><th class="num">ID</th><th>Item</th><th>Vendedor</th><th class="num">Qtd.</th><th class="num">Preço</th><th>Modo</th><th>Status</th><th>Criado em</th></tr></thead><tbody>' + rows + '</tbody>')
          : emptyState('Nenhum anúncio encontrado', listingsState.q ? 'Nenhum resultado para os filtros aplicados.' : 'Ainda não há anúncios na loja entre jogadores.', 'shop')) +
        '</section>';
      NDS.labelTables(ctx.contentEl);

      ctx.contentEl.querySelectorAll('[data-listing-status]').forEach(function (btn) {
        btn.addEventListener('click', function () {
          var st = btn.getAttribute('data-listing-status');
          if (!st || st === listingsState.status) return;
          listingsState.status = st;
          loadListingsPage(ctx);
        });
      });
      var form = ctx.contentEl.querySelector('#listing-search-form');
      if (form) {
        form.addEventListener('submit', function (e) {
          e.preventDefault();
          var input = ctx.contentEl.querySelector('#listing-search');
          listingsState.q = input ? input.value.trim() : '';
          loadListingsPage(ctx);
        });
      }
      var clearBtn = ctx.contentEl.querySelector('#listing-search-clear');
      if (clearBtn) {
        clearBtn.addEventListener('click', function () {
          listingsState.q = '';
          loadListingsPage(ctx);
        });
      }
    } catch (err) {
      if (token !== NDS.state.renderToken) return;
      if (NDS.handleGuardedError(err)) return;
      NDS.renderError(ctx.contentEl, (err && err.message) || 'Erro ao carregar anúncios.', function () { ctx.reload(); }, err && err.status === 403 ? 'Acesso negado' : 'Não foi possível carregar');
    }
  }

  NDS.adminLoaders.listings = function (ctx) {
    return loadListingsPage(ctx);
  };

  /* ------------------------------------------------------------------------
     Admin: settings
     ------------------------------------------------------------------------ */
  function isNumericKind(kind) {
    return /int|integer|number|decimal|float|double|money|coins?/.test(String(kind || '').toLowerCase()) && !/bool/.test(String(kind || '').toLowerCase());
  }

  function isBoolKind(kind) {
    return /bool|boolean/.test(String(kind || '').toLowerCase());
  }

  function isDecimalKind(kind) {
    return /decimal|float|double/.test(String(kind || '').toLowerCase());
  }

  function settingInputHTML(s) {
    var kind = String(s.kind || '');
    var raw = s.value === null || s.value === undefined ? '' : String(s.value);
    var keyAttr = esc(String(s.key || ''));
    if (isBoolKind(kind)) {
      var truthy = /^(true|1|yes|on)$/i.test(raw.trim());
      return '<select class="select" data-setting-input data-setting-key="' + keyAttr + '" aria-label="Valor de ' + esc(String(s.label || s.key || '')) + '">' +
        '<option value="true"' + (truthy ? ' selected' : '') + '>true</option>' +
        '<option value="false"' + (!truthy ? ' selected' : '') + '>false</option>' +
        '</select>';
    }
    if (isNumericKind(kind)) {
      var attrs = ' type="number" step="' + (isDecimalKind(kind) ? 'any' : '1') + '"';
      var min = toNumber(s.min);
      var max = toNumber(s.max);
      if (min !== null) attrs += ' min="' + esc(String(min)) + '"';
      if (max !== null) attrs += ' max="' + esc(String(max)) + '"';
      return '<input class="input" data-setting-input data-setting-key="' + keyAttr + '"' + attrs + ' value="' + esc(raw) + '" aria-label="Valor de ' + esc(String(s.label || s.key || '')) + '">';
    }
    return '<input class="input" type="text" data-setting-input data-setting-key="' + keyAttr + '" value="' + esc(raw) + '" aria-label="Valor de ' + esc(String(s.label || s.key || '')) + '">';
  }

  function settingRowHTML(s, index) {
    var kind = String(s.kind || '');
    var key = String(s.key || '');
    var unit = s.unit ? String(s.unit) : '';
    var min = toNumber(s.min);
    var max = toNumber(s.max);
    var meta = [];
    meta.push('Padrão: <strong>' + esc(s.default === null || s.default === undefined || s.default === '' ? '—' : String(s.default)) + '</strong>');
    if (unit) meta.push('Unidade: <strong>' + esc(unit) + '</strong>');
    if (isNumericKind(kind)) {
      if (min !== null || max !== null) {
        meta.push('Faixa: <strong>' + esc(min !== null ? String(min) : '−∞') + ' a ' + esc(max !== null ? String(max) : '+∞') + '</strong>');
      }
    }
    if (s.material) meta.push('Material: <strong class="mono">' + esc(String(s.material)) + '</strong>');
    if (kind) meta.push('Tipo: <strong>' + esc(humanize(kind)) + '</strong>');

    return '<div class="setting-row' + (s.overridden ? ' overridden' : '') + '" data-setting-row="' + esc(key) + '">' +
      '<div class="setting-info">' +
      '<div class="setting-label">' + esc(s.label || key || 'Configuração') + (s.overridden ? badge('Personalizado', 'gold') : badge('Padrão', 'muted')) + '</div>' +
      '<div class="setting-key">' + esc(key) + '</div>' +
      '<div class="setting-meta">' + meta.map(function (m) { return '<span>' + m + '</span>'; }).join('') + '</div>' +
      '</div>' +
      '<div class="setting-controls">' +
      '<div class="setting-input-row">' + settingInputHTML(s) +
      '<button type="button" class="btn btn-primary btn-sm" data-setting-save="' + esc(key) + '">' + icon('check', 14) + ' Salvar</button></div>' +
      '<div class="setting-error" data-setting-error></div>' +
      '</div>' +
      '</div>';
  }

  NDS.adminLoaders.settings = function (ctx) {
    return NDS.loadTab(ctx, function () {
      return api('/api/portal/admin/settings');
    }, function (data) {
      var d = data && typeof data === 'object' ? data : {};
      var settings = asArray(d.settings).filter(function (s) { return s && typeof s === 'object' && s.key; });
      var groups = asArray(d.groups).filter(function (g) { return typeof g === 'string'; });

      var grouped = {};
      var groupOrder = [];
      groups.forEach(function (g) { if (!grouped[g]) { grouped[g] = []; groupOrder.push(g); } });
      settings.forEach(function (s) {
        var g = typeof s.group === 'string' && s.group.trim() ? s.group : 'Outros';
        if (!grouped[g]) { grouped[g] = []; groupOrder.push(g); }
        grouped[g].push(s);
      });

      var groupsHtml = groupOrder.filter(function (g) { return grouped[g] && grouped[g].length; }).map(function (g) {
        var items = grouped[g].map(function (s, idx) { return settingRowHTML(s, idx); }).join('');
        return '<section class="settings-group">' +
          '<div class="settings-group-head"><h3>' + esc(g) + '</h3><span class="badge badge-muted">' + esc(formatNumber(grouped[g].length)) + '</span><span class="group-line"></span></div>' +
          items +
          '</section>';
      }).join('');

      var body = settings.length
        ? infoBanner('Edite os valores e clique em Salvar em cada linha. As alterações são validadas e registradas na auditoria; campos não salvos permanecem com o valor atual.', 'sliders') + groupsHtml
        : emptyState('Nenhuma configuração disponível', 'O catálogo de configurações de domínio não retornou itens.', 'sliders');

      var rootHtml = '<div id="settings-root">' + body + '</div>';
      ctx.contentEl.innerHTML = rootHtml;
      var settingsRoot = ctx.contentEl.querySelector('#settings-root');

      settingsRoot.addEventListener('click', async function (e) {
        var btn = e.target.closest('[data-setting-save]');
        if (!btn || btn.disabled) return;
        var row = btn.closest('[data-setting-row]');
        if (!row) return;
        var key = btn.getAttribute('data-setting-save') || '';
        var input = row.querySelector('[data-setting-input]');
        var errorEl = row.querySelector('[data-setting-error]');
        if (!key || !input) return;
        if (errorEl) errorEl.textContent = '';

        var setting = null;
        for (var i = 0; i < settings.length; i++) {
          if (String(settings[i].key) === String(key)) { setting = settings[i]; break; }
        }
        if (!setting) return;
        var kind = String(setting.kind || '');
        var rawValue = input.value;
        var value = rawValue;
        if (isNumericKind(kind)) {
          var trimmed = String(rawValue).trim();
          if (!trimmed) {
            if (errorEl) errorEl.textContent = 'Informe um valor numérico.';
            input.focus();
            return;
          }
          var num = Number(trimmed.replace(',', '.'));
          if (!Number.isFinite(num)) {
            if (errorEl) errorEl.textContent = 'Informe um número válido.';
            input.focus();
            return;
          }
          if (!isDecimalKind(kind) && !Number.isInteger(num)) {
            if (errorEl) errorEl.textContent = 'Informe um número inteiro.';
            input.focus();
            return;
          }
          var min = toNumber(setting.min);
          var max = toNumber(setting.max);
          if (min !== null && min !== undefined && num < min) {
            if (errorEl) errorEl.textContent = 'Valor abaixo do mínimo permitido (' + String(min) + ').';
            input.focus();
            return;
          }
          if (max !== null && max !== undefined && num > max) {
            if (errorEl) errorEl.textContent = 'Valor acima do máximo permitido (' + String(max) + ').';
            input.focus();
            return;
          }
          value = trimmed.replace(',', '.');
        } else if (!isBoolKind(kind)) {
          if (String(rawValue).trim() === '') {
            if (errorEl) errorEl.textContent = 'Informe um valor.';
            input.focus();
            return;
          }
          value = String(rawValue);
        } else {
          value = rawValue === 'true' ? 'true' : 'false';
        }

        NDS.setButtonBusy(btn, true, 'Salvando...', btn.innerHTML);
        try {
          var res = await api('/api/portal/admin/settings/' + encodeURIComponent(key), {
            method: 'PUT',
            body: { value: value }
          });
          if (ctx.token !== NDS.state.renderToken) return;
          var updated = res && res.setting && typeof res.setting === 'object' ? res.setting : null;
          if (updated) {
            for (var j = 0; j < settings.length; j++) {
              if (String(settings[j].key) === String(updated.key || key)) { settings[j] = updated; break; }
            }
            var tmp = document.createElement('div');
            var newRowHtml = settingRowHTML(updated, 0);
            tmp.innerHTML = newRowHtml;
            var newRow = tmp.firstElementChild;
            if (newRow && row.parentNode) row.parentNode.replaceChild(newRow, row);
          } else {
            NDS.setButtonBusy(btn, false, '', btn.innerHTML);
          }
          toast('Configuração salva: ' + (setting.label || key) + '.', 'success');
        } catch (err) {
          if (ctx.token !== NDS.state.renderToken) return;
          if (NDS.handleGuardedError(err)) return;
          NDS.setButtonBusy(btn, false, '', btn.innerHTML);
          var msg = (err && err.message) || 'Não foi possível salvar a configuração.';
          if (errorEl) errorEl.textContent = msg;
          toast(msg, 'error');
        }
      });
    });
  };

  /* ------------------------------------------------------------------------
     Admin: audit
     ------------------------------------------------------------------------ */
  async function loadAuditPage(ctx) {
    var token = ctx.token;
    NDS.setLoading(ctx.contentEl);
    var qs = 'limit=100' + (auditState.q ? '&q=' + encodeURIComponent(auditState.q) : '');
    try {
      var data = await api('/api/portal/admin/audit?' + qs);
      if (token !== NDS.state.renderToken || !ctx.contentEl.isConnected) return;
      var entries = asArray(data && data.entries).filter(function (e) { return e && typeof e === 'object'; });

      var rows = entries.map(function (entry, idx) {
        var hasData = (entry.payload !== null && entry.payload !== undefined) ||
          (entry.before !== null && entry.before !== undefined) ||
          (entry.after !== null && entry.after !== undefined);
        var actor = entry.actor_name || entry.actor_uuid || '—';
        var detailBlocks = [
          jsonBlock('Payload', entry.payload),
          jsonBlock('Antes (before)', entry.before),
          jsonBlock('Depois (after)', entry.after)
        ].filter(Boolean).join('');
        var detailHtml = detailBlocks
          ? '<div class="json-grid">' + detailBlocks + '</div>'
          : '<p class="text-small text-muted mb-0">Sem payload, before ou after registrados para este evento.</p>';
        return '<tr class="audit-row">' +
          '<td class="nowrap">' + esc(formatDate(entry.at)) + '<span class="cell-sub">' + esc(formatRelative(entry.at)) + '</span></td>' +
          '<td>' + statusOrDash(entry.source) + '</td>' +
          '<td class="break-word">' + statusOrDash(entry.entity) + '</td>' +
          '<td>' + badge(entry.op ? String(entry.op) : '—', 'muted') + '</td>' +
          '<td class="mono break-word">' + statusOrDash(entry.row_key) + '</td>' +
          '<td>' + statusOrDash(actor) + (entry.actor_uuid ? '<span class="cell-sub mono break-word">' + esc(String(entry.actor_uuid)) + '</span>' : '') + '</td>' +
          '<td><div class="table-actions"><button type="button" class="btn btn-outline btn-sm" data-audit-toggle="' + idx + '" aria-expanded="false"' + (hasData ? '' : ' disabled') + '>' + icon('chevron-down', 14) + ' <span>Dados</span></button></div></td>' +
          '</tr>' +
          '<tr class="audit-detail hidden" data-audit-detail="' + idx + '"><td colspan="7">' + detailHtml + '</td></tr>';
      }).join('');

      ctx.contentEl.innerHTML =
        '<section class="section-card">' +
        '<div class="section-card-head"><div class="section-card-title">' + icon('history', 17) + 'Registro de auditoria<span class="count">' + esc(formatNumber(entries.length)) + '</span></div></div>' +
        '<form class="toolbar" id="audit-search-form">' +
        '<div class="search-box">' + icon('search', 16) + '<input class="input" type="search" id="audit-search" placeholder="Buscar por entidade, ator, operação..." value="' + esc(auditState.q) + '" aria-label="Buscar na auditoria" autocomplete="off"></div>' +
        '<button type="submit" class="btn btn-primary btn-sm">' + icon('search', 15) + ' Buscar</button>' +
        (auditState.q ? '<button type="button" class="btn btn-ghost btn-sm" id="audit-search-clear">Limpar</button>' : '') +
        '</form>' +
        (entries.length
          ? tableWrap('<thead><tr><th>Data</th><th>Fonte</th><th>Entidade</th><th>Op</th><th>Row key</th><th>Ator</th><th></th></tr></thead><tbody>' + rows + '</tbody>')
          : emptyState('Nenhum registro de auditoria', auditState.q ? 'Nenhum resultado para a busca informada.' : 'As ações administrativas e alterações auditadas aparecerão aqui.', 'history')) +
        '</section>';
      NDS.labelTables(ctx.contentEl);

      var form = ctx.contentEl.querySelector('#audit-search-form');
      if (form) {
        form.addEventListener('submit', function (e) {
          e.preventDefault();
          var input = ctx.contentEl.querySelector('#audit-search');
          auditState.q = input ? input.value.trim() : '';
          loadAuditPage(ctx);
        });
      }
      var clearBtn = ctx.contentEl.querySelector('#audit-search-clear');
      if (clearBtn) {
        clearBtn.addEventListener('click', function () {
          auditState.q = '';
          loadAuditPage(ctx);
        });
      }
      ctx.contentEl.querySelectorAll('[data-audit-toggle]').forEach(function (btn) {
        btn.addEventListener('click', function () {
          var idx = btn.getAttribute('data-audit-toggle');
          var detail = ctx.contentEl.querySelector('[data-audit-detail="' + (window.CSS && CSS.escape ? CSS.escape(String(idx)) : String(idx)) + '"]');
          if (!detail) return;
          var open = detail.classList.toggle('hidden') === false;
          btn.setAttribute('aria-expanded', open ? 'true' : 'false');
          var label = btn.querySelector('span');
          if (label) label.textContent = open ? 'Fechar' : 'Dados';
        });
      });
    } catch (err) {
      if (token !== NDS.state.renderToken) return;
      if (NDS.handleGuardedError(err)) return;
      NDS.renderError(ctx.contentEl, (err && err.message) || 'Erro ao carregar auditoria.', function () { ctx.reload(); }, err && err.status === 403 ? 'Acesso negado' : 'Não foi possível carregar');
    }
  }

  NDS.adminLoaders.audit = function (ctx) {
    return loadAuditPage(ctx);
  };
})();
