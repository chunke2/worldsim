<script>
  import { onMount } from 'svelte';
  import { api, apiUpload } from '../lib/api.js';
  import { addToast, showConfirm, taskRunning } from '../lib/stores.js';

  export let mode = 'all'; // glossary | power | all

  let activeTab = mode === 'power' ? 'power' : 'glossary'; // glossary | power | ability
  $: if (mode === 'glossary') activeTab = 'glossary';
  $: if (mode === 'power' && activeTab === 'glossary') activeTab = 'power';
  let codex = { glossary: [], power_ranks: [], abilities: [] };
  let searchQuery = '';
  let abilityKindFilter = 'all';

  let fileInput;
  let parsing = false;

  // 批量选择状态
  let batchMode = { glossary: false, power: false, ability: false };
  let selectedIds = { glossary: [], power: [], ability: [] };

  function toggleBatchMode(kind) {
    batchMode = { ...batchMode, [kind]: !batchMode[kind] };
    if (!batchMode[kind]) selectedIds = { ...selectedIds, [kind]: [] };
  }
  function toggleSelectAll(kind, items) {
    const ids = items.map(x => x.id);
    const allSelected = ids.length > 0 && ids.every(id => selectedIds[kind].includes(id));
    selectedIds = { ...selectedIds, [kind]: allSelected ? [] : ids };
  }
  function batchDelete(kind) {
    const ids = selectedIds[kind] || [];
    if (ids.length === 0) return;
    showConfirm(`确定批量删除选中的 ${ids.length} 条记录吗？`, async () => {
      try {
        codex = await api('POST', '/api/codex/batch-delete', { kind, ids });
        selectedIds = { ...selectedIds, [kind]: [] };
        batchMode = { ...batchMode, [kind]: false };
        addToast(`已批量删除 ${ids.length} 条记录`, 'success');
      } catch (e) { addToast(e.message, 'error'); }
    });
  }

  // Glossary form
  let showGForm = false, editGID = null;
  let gTerm = '', gAlias = '', gCategory = '', gDef = '';

  // PowerRank form
  let showPForm = false, editPID = null;
  let pOrder = 1, pName = '', pCriteria = '', pLimits = '', pCost = '';

  // Ability form
  let showAForm = false, editAID = null;
  let aKind = 'ability', aName = '', aTier = '', aOwner = '', aEffect = '', aCost = '';

  onMount(loadCodex);

  async function loadCodex() {
    try {
      const data = await api('GET', '/api/codex');
      codex = {
        glossary: data?.glossary || [],
        power_ranks: data?.power_ranks || [],
        abilities: data?.abilities || [],
      };
    } catch (e) {}
  }

  async function handleFilesSelected(e) {
    const files = e.currentTarget.files;
    if (!files || files.length === 0) return;
    parsing = true;
    try {
      const fd = new FormData();
      for (const f of Array.from(files)) fd.append('file', f);
      fd.append('scope', activeTab);
      const res = await apiUpload('/api/codex/parse-file', fd);
      if (res.codex) codex = res.codex;
      const r = res.result || {};
      addToast(
        `解析完成：新增术语 ${r.added_glossary || 0} 条、战力阶位 ${r.added_power_ranks || 0} 级、能力/职业/器物 ${r.added_abilities || 0} 项`,
        'success'
      );
    } catch (err) {
      addToast(err.message || '解析失败', 'error');
    } finally {
      parsing = false;
      if (fileInput) fileInput.value = '';
    }
  }

  // —— Glossary CRUD ——
  function openGForm(item) {
    showGForm = true;
    if (item) {
      editGID = item.id; gTerm = item.term; gAlias = item.alias || ''; gCategory = item.category || ''; gDef = item.definition;
    } else {
      editGID = null; gTerm = ''; gAlias = ''; gCategory = ''; gDef = '';
    }
  }
  async function saveGlossary() {
    if (!gTerm.trim() || !gDef.trim()) { addToast('请填写术语名称和定义', 'error'); return; }
    const body = { term: gTerm.trim(), alias: gAlias.trim(), category: gCategory.trim(), definition: gDef.trim() };
    try {
      codex = editGID ? await api('PUT', '/api/codex/glossary/' + editGID, body) : await api('POST', '/api/codex/glossary', body);
      showGForm = false;
      addToast('术语已保存', 'success');
    } catch (e) { addToast(e.message, 'error'); }
  }
  function deleteGlossary(id) {
    showConfirm('确定删除这条术语吗？', async () => {
      try { codex = await api('DELETE', '/api/codex/glossary/' + id); } catch (e) { addToast(e.message, 'error'); }
    });
  }

  // —— PowerRank CRUD ——
  function openPForm(item) {
    showPForm = true;
    if (item) {
      editPID = item.id; pOrder = item.order; pName = item.name; pCriteria = item.criteria || ''; pLimits = item.limits || ''; pCost = item.cost || '';
    } else {
      editPID = null; pOrder = (codex.power_ranks?.length || 0) + 1; pName = ''; pCriteria = ''; pLimits = ''; pCost = '';
    }
  }
  async function savePower() {
    if (!pName.trim()) { addToast('请填写阶位名称', 'error'); return; }
    const body = { order: Number(pOrder) || 1, name: pName.trim(), criteria: pCriteria.trim(), limits: pLimits.trim(), cost: pCost.trim() };
    try {
      codex = editPID ? await api('PUT', '/api/codex/power/' + editPID, body) : await api('POST', '/api/codex/power', body);
      showPForm = false;
      addToast('战力阶位已保存', 'success');
    } catch (e) { addToast(e.message, 'error'); }
  }
  function deletePower(id) {
    showConfirm('确定删除这个战力阶位吗？', async () => {
      try { codex = await api('DELETE', '/api/codex/power/' + id); } catch (e) { addToast(e.message, 'error'); }
    });
  }

  // —— Ability CRUD ——
  const kindLabels = { ability: '能力/技能', profession: '职业/行当', artifact: '器物/神器' };
  function openAForm(item) {
    showAForm = true;
    if (item) {
      editAID = item.id; aKind = item.kind || 'ability'; aName = item.name; aTier = item.tier || ''; aOwner = item.owner || ''; aEffect = item.effect; aCost = item.cost || '';
    } else {
      editAID = null; aKind = abilityKindFilter === 'all' ? 'ability' : abilityKindFilter; aName = ''; aTier = ''; aOwner = ''; aEffect = ''; aCost = '';
    }
  }
  async function saveAbility() {
    if (!aName.trim() || !aEffect.trim()) { addToast('请填写名称和效果', 'error'); return; }
    const body = { kind: aKind, name: aName.trim(), tier: aTier.trim(), owner: aOwner.trim(), effect: aEffect.trim(), cost: aCost.trim() };
    try {
      codex = editAID ? await api('PUT', '/api/codex/ability/' + editAID, body) : await api('POST', '/api/codex/ability', body);
      showAForm = false;
      addToast('档案已保存', 'success');
    } catch (e) { addToast(e.message, 'error'); }
  }
  function deleteAbility(id) {
    showConfirm('确定删除这条记录吗？', async () => {
      try { codex = await api('DELETE', '/api/codex/ability/' + id); } catch (e) { addToast(e.message, 'error'); }
    });
  }

  $: q = searchQuery.trim().toLowerCase();
  $: filteredGlossary = (codex.glossary || []).filter(g => !q || g.term.toLowerCase().includes(q) || (g.alias || '').toLowerCase().includes(q) || g.definition.toLowerCase().includes(q));
  $: filteredPower = (codex.power_ranks || []).filter(p => !q || p.name.toLowerCase().includes(q) || (p.limits || '').toLowerCase().includes(q));
  $: filteredAbilities = (codex.abilities || []).filter(a => (abilityKindFilter === 'all' || a.kind === abilityKindFilter) && (!q || a.name.toLowerCase().includes(q) || (a.owner || '').toLowerCase().includes(q) || a.effect.toLowerCase().includes(q)));
</script>

<input
  bind:this={fileInput}
  type="file"
  class="hidden"
  multiple
  accept=".txt,.md,.markdown,.json,.csv,.yaml,.yml,.docx"
  on:change={handleFilesSelected}
/>

<div class="space-y-3">
  <div class="flex items-center justify-between flex-wrap gap-2 px-1">
    <div>
      {#if mode === 'glossary'}
        <h2 class="text-base font-semibold">📖 术语表管理</h2>
        <p class="text-xs text-base-content/55">锁定专有名词标准写法、别名与权威定义，防止长篇写作中中英混用或前后矛盾。</p>
      {:else if mode === 'power'}
        <h2 class="text-base font-semibold">⚔️ 战力刻度与能力档案</h2>
        <p class="text-xs text-base-content/55">记录战力境界红线与能力/职业/器物的代价限制，每章 FactCheck 会自动对照核查防吃书。</p>
      {:else}
        <h2 class="text-base font-semibold">🧬 术语表、战力刻度与能力档案</h2>
        <p class="text-xs text-base-content/55">统一规范专有名词译名、战力境界红线与能力/职业/器物代价，每章 FactCheck 会自动对照核查防吃书。</p>
      {/if}
    </div>
    <button class="btn btn-accent btn-xs" on:click={() => fileInput?.click()} disabled={$taskRunning || parsing}>
      {#if parsing}
        <span class="loading loading-spinner loading-xs"></span>正在解析导入...
      {:else if mode === 'glossary'}
        📥 上传术语文件（支持多选）
      {:else if mode === 'power'}
        📥 上传战力/能力文件（支持多选）
      {:else}
        📥 上传术语/战力/能力文件（支持多选）
      {/if}
    </button>
  </div>

  <div class="flex items-center justify-between flex-wrap gap-2">
    <div class="tabs tabs-box tabs-sm bg-base-200">
      {#if mode !== 'power'}
        <button class="tab {activeTab === 'glossary' ? 'tab-active' : ''}" on:click={() => activeTab = 'glossary'}>
          📖 术语管理 ({codex.glossary?.length || 0})
        </button>
      {/if}
      {#if mode !== 'glossary'}
        <button class="tab {activeTab === 'power' ? 'tab-active' : ''}" on:click={() => activeTab = 'power'}>
          ⚔️ 战力刻度 ({codex.power_ranks?.length || 0})
        </button>
        <button class="tab {activeTab === 'ability' ? 'tab-active' : ''}" on:click={() => activeTab = 'ability'}>
          ✨ 能力 / 职业 / 器物 ({codex.abilities?.length || 0})
        </button>
      {/if}
    </div>
    <input type="text" class="input input-xs input-bordered w-48" bind:value={searchQuery} placeholder="🔍 搜索词条/名称..." />
  </div>

  {#if activeTab === 'glossary'}
    <div class="card bg-base-200 shadow-sm">
      <div class="card-body p-4 gap-2">
        <div class="flex justify-between items-center flex-wrap gap-1.5">
          <span class="text-xs text-base-content/60">锁定专有名词标准写法与定义，防止长篇写作中中英混用或前后矛盾。</span>
          <div class="flex gap-1.5 items-center">
            {#if filteredGlossary.length > 0}
              {#if batchMode.glossary}
                <button class="btn btn-ghost btn-xs" on:click={() => toggleSelectAll('glossary', filteredGlossary)}>全选</button>
                <button class="btn btn-error btn-xs" disabled={selectedIds.glossary.length === 0} on:click={() => batchDelete('glossary')}>🗑 删除 ({selectedIds.glossary.length})</button>
              {/if}
              <button class="btn btn-ghost btn-xs" on:click={() => toggleBatchMode('glossary')}>{batchMode.glossary ? '取消批量' : '☑️ 批量删除'}</button>
            {/if}
            <button class="btn btn-primary btn-xs" on:click={() => openGForm(null)}>+ 添加术语</button>
          </div>
        </div>

        {#if showGForm}
          <div class="bg-base-300 rounded-lg p-3 space-y-2">
            <div class="grid grid-cols-3 gap-2">
              <input type="text" class="input input-sm" bind:value={gTerm} placeholder="标准术语名（必填）" />
              <input type="text" class="input input-sm" bind:value={gAlias} placeholder="别名 / 英文原名（可选）" />
              <input type="text" class="input input-sm" bind:value={gCategory} placeholder="分类（如：组织/地点/概念）" />
            </div>
            <textarea class="textarea textarea-sm w-full h-16" bind:value={gDef} placeholder="权威定义与使用规范..."></textarea>
            <div class="flex gap-1.5 justify-end">
              <button class="btn btn-ghost btn-xs" on:click={() => showGForm = false}>取消</button>
              <button class="btn btn-success btn-xs" on:click={saveGlossary}>保存</button>
            </div>
          </div>
        {/if}

        {#if filteredGlossary.length === 0}
          <p class="text-xs text-base-content/45 py-4 text-center">暂无术语，点击右上角添加或上传 `glossary.md` 自动解析。</p>
        {:else}
          <div class="space-y-1.5">
            {#each filteredGlossary as g (g.id)}
              <div class="bg-base-300 rounded-lg p-2.5 flex items-start gap-2 group">
                {#if batchMode.glossary}
                  <input type="checkbox" class="checkbox checkbox-xs mt-1 shrink-0" bind:group={selectedIds.glossary} value={g.id} />
                {/if}
                <div class="flex-1 min-w-0">
                  <div class="text-sm font-medium flex items-center gap-1.5 flex-wrap">
                    <span>{g.term}</span>
                    {#if g.alias}<span class="text-xs text-base-content/50">({g.alias})</span>{/if}
                    {#if g.category}<span class="badge badge-xs badge-outline">{g.category}</span>{/if}
                  </div>
                  <div class="text-xs text-base-content/70 mt-0.5 whitespace-pre-wrap">{g.definition}</div>
                </div>
                <div class="flex gap-1 opacity-0 group-hover:opacity-100 transition-opacity shrink-0">
                  <button class="btn btn-ghost btn-xs px-1" on:click={() => openGForm(g)}>编辑</button>
                  <button class="btn btn-ghost btn-xs px-1 text-error" on:click={() => deleteGlossary(g.id)}>删除</button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {:else if activeTab === 'power'}
    <div class="card bg-base-200 shadow-sm">
      <div class="card-body p-4 gap-2">
        <div class="flex justify-between items-center flex-wrap gap-1.5">
          <span class="text-xs text-base-content/60">按阶位顺序记录境界特征、战力上限与越级红线，每章核查都会优先对照本表。</span>
          <div class="flex gap-1.5 items-center">
            {#if filteredPower.length > 0}
              {#if batchMode.power}
                <button class="btn btn-ghost btn-xs" on:click={() => toggleSelectAll('power', filteredPower)}>全选</button>
                <button class="btn btn-error btn-xs" disabled={selectedIds.power.length === 0} on:click={() => batchDelete('power')}>🗑 删除 ({selectedIds.power.length})</button>
              {/if}
              <button class="btn btn-ghost btn-xs" on:click={() => toggleBatchMode('power')}>{batchMode.power ? '取消批量' : '☑️ 批量删除'}</button>
            {/if}
            <button class="btn btn-primary btn-xs" on:click={() => openPForm(null)}>+ 添加阶位</button>
          </div>
        </div>

        {#if showPForm}
          <div class="bg-base-300 rounded-lg p-3 space-y-2">
            <div class="grid grid-cols-[90px_1fr] gap-2">
              <input type="number" min="1" class="input input-sm" bind:value={pOrder} placeholder="阶位" />
              <input type="text" class="input input-sm" bind:value={pName} placeholder="阶位名称（如：二阶·借壳行者）" />
            </div>
            <input type="text" class="input input-sm w-full" bind:value={pCriteria} placeholder="晋升条件 / 核心特征" />
            <input type="text" class="input input-sm w-full" bind:value={pLimits} placeholder="战力上限与越级红线（如：不可正面硬刚三阶）" />
            <input type="text" class="input input-sm w-full" bind:value={pCost} placeholder="代价 / 侵蚀 / 反噬" />
            <div class="flex gap-1.5 justify-end">
              <button class="btn btn-ghost btn-xs" on:click={() => showPForm = false}>取消</button>
              <button class="btn btn-success btn-xs" on:click={savePower}>保存</button>
            </div>
          </div>
        {/if}

        {#if filteredPower.length === 0}
          <p class="text-xs text-base-content/45 py-4 text-center">暂无战力刻度记录，点击右上角添加或上传 `power_scaling_spec.md` 自动解析。</p>
        {:else}
          <div class="space-y-1.5">
            {#each filteredPower as p (p.id)}
              <div class="bg-base-300 rounded-lg p-2.5 flex items-start gap-2.5 group">
                {#if batchMode.power}
                  <input type="checkbox" class="checkbox checkbox-xs mt-1 shrink-0" bind:group={selectedIds.power} value={p.id} />
                {/if}
                <span class="badge badge-sm badge-primary shrink-0 mt-0.5">第 {p.order} 阶</span>
                <div class="flex-1 min-w-0 space-y-0.5 text-xs">
                  <div class="text-sm font-semibold">{p.name}</div>
                  {#if p.criteria}<div><span class="text-base-content/50">特征：</span>{p.criteria}</div>{/if}
                  {#if p.limits}<div class="text-warning"><span class="font-medium">红线：</span>{p.limits}</div>{/if}
                  {#if p.cost}<div class="text-error/80"><span class="font-medium">代价：</span>{p.cost}</div>{/if}
                </div>
                <div class="flex gap-1 opacity-0 group-hover:opacity-100 transition-opacity shrink-0">
                  <button class="btn btn-ghost btn-xs px-1" on:click={() => openPForm(p)}>编辑</button>
                  <button class="btn btn-ghost btn-xs px-1 text-error" on:click={() => deletePower(p.id)}>删除</button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {:else}
    <div class="card bg-base-200 shadow-sm">
      <div class="card-body p-4 gap-2">
        <div class="flex justify-between items-center flex-wrap gap-2">
          <div class="tabs tabs-box tabs-xs bg-base-300">
            <button class="tab {abilityKindFilter === 'all' ? 'tab-active' : ''}" on:click={() => abilityKindFilter = 'all'}>全部</button>
            <button class="tab {abilityKindFilter === 'ability' ? 'tab-active' : ''}" on:click={() => abilityKindFilter = 'ability'}>能力/技能</button>
            <button class="tab {abilityKindFilter === 'profession' ? 'tab-active' : ''}" on:click={() => abilityKindFilter = 'profession'}>职业/行当</button>
            <button class="tab {abilityKindFilter === 'artifact' ? 'tab-active' : ''}" on:click={() => abilityKindFilter = 'artifact'}>器物/神器</button>
          </div>
          <div class="flex gap-1.5 items-center">
            {#if filteredAbilities.length > 0}
              {#if batchMode.ability}
                <button class="btn btn-ghost btn-xs" on:click={() => toggleSelectAll('ability', filteredAbilities)}>全选</button>
                <button class="btn btn-error btn-xs" disabled={selectedIds.ability.length === 0} on:click={() => batchDelete('ability')}>🗑 删除 ({selectedIds.ability.length})</button>
              {/if}
              <button class="btn btn-ghost btn-xs" on:click={() => toggleBatchMode('ability')}>{batchMode.ability ? '取消批量' : '☑️ 批量删除'}</button>
            {/if}
            <button class="btn btn-primary btn-xs" on:click={() => openAForm(null)}>+ 添加记录</button>
          </div>
        </div>

        {#if showAForm}
          <div class="bg-base-300 rounded-lg p-3 space-y-2">
            <div class="grid grid-cols-2 gap-2">
              <select class="select select-sm" bind:value={aKind}>
                <option value="ability">能力/技能</option>
                <option value="profession">职业/行当</option>
                <option value="artifact">器物/神器</option>
              </select>
              <input type="text" class="input input-sm" bind:value={aName} placeholder="名称（必填）" />
              <input type="text" class="input input-sm" bind:value={aTier} placeholder="阶位/门槛（可选）" />
              <input type="text" class="input input-sm" bind:value={aOwner} placeholder="持有者 / 适用流派（可选）" />
            </div>
            <textarea class="textarea textarea-sm w-full h-16" bind:value={aEffect} placeholder="核心效果 / 机制说明（必填）"></textarea>
            <input type="text" class="input input-sm w-full" bind:value={aCost} placeholder="代价 / 冷却 / 限制条件" />
            <div class="flex gap-1.5 justify-end">
              <button class="btn btn-ghost btn-xs" on:click={() => showAForm = false}>取消</button>
              <button class="btn btn-success btn-xs" on:click={saveAbility}>保存</button>
            </div>
          </div>
        {/if}

        {#if filteredAbilities.length === 0}
          <p class="text-xs text-base-content/45 py-4 text-center">暂无记录，点击右上角添加或上传 `ability_catalog` / `artifact_catalog` / `professions_catalog` 自动解析。</p>
        {:else}
          <div class="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-2">
            {#each filteredAbilities as a (a.id)}
              <div class="bg-base-300 rounded-lg p-2.5 flex items-start gap-2 group">
                {#if batchMode.ability}
                  <input type="checkbox" class="checkbox checkbox-xs mt-1 shrink-0" bind:group={selectedIds.ability} value={a.id} />
                {/if}
                <div class="flex-1 min-w-0 space-y-0.5 text-xs">
                  <div class="text-sm font-semibold flex items-center gap-1.5 flex-wrap">
                    <span>{a.name}</span>
                    <span class="badge badge-xs badge-outline">{kindLabels[a.kind] || a.kind}</span>
                    {#if a.tier}<span class="badge badge-xs badge-secondary">{a.tier}</span>{/if}
                  </div>
                  {#if a.owner}<div class="text-base-content/50">持有/适用：{a.owner}</div>{/if}
                  <div class="text-base-content/75 whitespace-pre-wrap">{a.effect}</div>
                  {#if a.cost}<div class="text-error/80">代价/限制：{a.cost}</div>{/if}
                </div>
                <div class="flex gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity shrink-0">
                  <button class="btn btn-ghost btn-xs px-1" on:click={() => openAForm(a)}>编辑</button>
                  <button class="btn btn-ghost btn-xs px-1 text-error" on:click={() => deleteAbility(a.id)}>删除</button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {/if}
</div>
