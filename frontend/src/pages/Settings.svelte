<script>
  import { onMount } from 'svelte';
  import { api, apiUpload } from '../lib/api.js';
  import { config, progress, settings, editingCharID, editingWvID, wvFilter, addToast, showConfirm, taskRunning } from '../lib/stores.js';
  import { navigate } from '../lib/router.js';
  import { t } from '../lib/i18n/index.js';

  export let sendToChat = async () => {};

  function stripNameMarks(name) {
    return (name.startsWith('「') && name.endsWith('」')) ? name.slice(1, -1) : name;
  }

  let showCharForm = false;
  let showWvForm = false;
  let charCollapse = false;
  let wvCollapse = false;

  // 核心规则与禁令表单状态
  let showRuleForm = false;
  let editingRuleID = null;
  let ruleName = '', ruleDescription = '', ruleTags = '';
  let extractingRules = false;
  let settingsFileInput;
  let parsingSettingsFile = false;
  let settingsFileScope = 'all'; // all | rules

  // 批量选择状态
  let batchMode = { rules: false, characters: false, scenes: false, worldview: false, organizations: false, relations: false };
  let selectedIds = { rules: [], characters: [], scenes: [], worldview: [], organizations: [], relations: [] };

  function toggleBatchMode(key) {
    batchMode = { ...batchMode, [key]: !batchMode[key] };
    if (!batchMode[key]) selectedIds = { ...selectedIds, [key]: [] };
  }
  function toggleSelectAll(key, items) {
    const ids = items.map(x => x.id);
    const allSelected = ids.length > 0 && ids.every(id => selectedIds[key].includes(id));
    selectedIds = { ...selectedIds, [key]: allSelected ? [] : ids };
  }
  function batchDeleteSettings(key, apiKind) {
    const ids = selectedIds[key] || [];
    if (ids.length === 0) return;
    showConfirm(`确定批量删除选中的 ${ids.length} 条记录吗？`, async () => {
      try {
        const updated = await api('POST', '/api/settings/batch-delete', { kind: apiKind, ids });
        settings.set(updated);
        selectedIds = { ...selectedIds, [key]: [] };
        batchMode = { ...batchMode, [key]: false };
        addToast(`已批量删除 ${ids.length} 条记录`, 'success');
      } catch (e) { addToast(e.message, 'error'); }
    });
  }

  function triggerSettingsFileUpload(scope) {
    settingsFileScope = scope;
    settingsFileInput?.click();
  }

  async function handleSettingsFilesSelected(e) {
    const files = e.currentTarget.files;
    if (!files || files.length === 0) return;
    parsingSettingsFile = true;
    try {
      const fd = new FormData();
      for (const f of Array.from(files)) {
        fd.append('file', f);
      }
      fd.append('scope', settingsFileScope);
      const res = await apiUpload('/api/settings/parse-file', fd);
      if (res.settings) settings.set(res.settings);
      if (res.config) config.set(res.config);
      const r = res.result || {};
      if (settingsFileScope === 'rules') {
        addToast(`AI 已从文件提炼 ${r.added_rules || 0} 条核心规则/禁令`, (r.added_rules || 0) > 0 ? 'success' : 'info');
      } else {
        addToast(
          `解析完成：新增规则 ${r.added_rules || 0} 条、角色 ${r.added_characters || 0} 个、世界观 ${r.added_worldview || 0} 条、组织 ${r.added_organizations || 0} 个`,
          'success'
        );
      }
    } catch (err) {
      addToast(err.message || '解析设定文件失败', 'error');
    } finally {
      parsingSettingsFile = false;
      if (settingsFileInput) settingsFileInput.value = '';
    }
  }

  let charName = '', charAge = '', charAppearance = '', charPersonality = '', charBackground = '', charMotivation = '', charAbilities = '', charNotes = '';
  let wvName = '', wvCategory = 'other', wvDescription = '', wvTags = '';

  let showOrgForm = false, orgCollapse = false;
  let orgName = '', orgType = '', orgDescription = '';
  let orgMembers = [];
  let editingOrgID = null;

  let showSceneForm = false, sceneCollapse = false;
  let editingSceneID = null;
  let expandedSceneIds = {};
  let sceneName = '', sceneTier = '', sceneArcRef = '', sceneScale = '', sceneRules = '', sceneEntities = '', sceneRewards = '', sceneTags = '', sceneNotes = '';

  let showRelForm = false, relCollapse = false;
  let relSource = '', relTarget = '', relLabel = '';
  let editingRelID = null;

  let localStoryCfg = { type: '', title: '', chapter_count: 30, target_words_per_chapter: 2500, writing_style: '', writing_pov: '', story_synopsis: '' };
  let storyCfgSnapshot = '';

  $: if ($config?.story) {
    const snap = JSON.stringify($config.story);
    if (snap !== storyCfgSnapshot) {
      localStoryCfg = { ...$config.story };
      storyCfgSnapshot = snap;
    }
  }

  $: hasAccepted = $progress?.chapters?.some(c => c.status === 'accepted') || false;

  $: chars = ($settings?.characters || []);
  $: allWvs = ($settings?.worldview || []);
  $: coreRules = allWvs.filter(w => w.category === 'rule');
  $: filteredWvs = $wvFilter === 'all' ? allWvs : allWvs.filter(w => w.category === $wvFilter);
  $: orgs = ($settings?.organizations || []);
  $: scenes = ($settings?.scenes || []);
  $: rels = ($settings?.relations || []);

  const entityIcons = { character: '👤', organization: '🏛️', worldview: '🌍' };

  $: entityOptions = [
    ...chars.map(c => ({ key: 'character:' + c.id, label: '👤 ' + c.name })),
    ...orgs.map(o => ({ key: 'organization:' + o.id, label: '🏛️ ' + o.name })),
    ...allWvs.map(w => ({ key: 'worldview:' + w.id, label: '🌍 ' + w.name })),
  ];

  $: nameById = (() => {
    const m = {};
    chars.forEach(c => m[c.id] = c.name);
    orgs.forEach(o => m[o.id] = o.name);
    allWvs.forEach(w => m[w.id] = w.name);
    return m;
  })();

  $: catLabels = {
    geography: $t('config.wv.cat.geography'),
    faction: $t('config.wv.cat.faction'),
    rule: $t('config.wv.cat.rule'),
    history: $t('config.wv.cat.history'),
    other: $t('config.wv.cat.other'),
  };
  $: wvTabs = [
    ['all', $t('config.wv.cat.all')],
    ['geography', $t('config.wv.cat.geography')],
    ['faction', $t('config.wv.cat.faction')],
    ['rule', $t('config.wv.cat.rule')],
    ['history', $t('config.wv.cat.history')],
    ['other', $t('config.wv.cat.other')],
  ];

  onMount(async () => {
    try { config.set(await api('GET', '/api/config')); } catch (e) {}
    try { settings.set(await api('GET', '/api/settings')); } catch (e) {}
  });

  async function saveStorySynopsis() {
    const prev = $config?.story || {};
    const story = {
      ...prev,
      ...localStoryCfg,
      chapter_count: Number(localStoryCfg.chapter_count) || 30,
      target_words_per_chapter: Number(localStoryCfg.target_words_per_chapter) || 2500,
    };
    const settingsChanged = story.story_synopsis !== prev.story_synopsis;
    try {
      const saved = await api('PUT', '/api/config', { ...($config || {}), story });
      config.set(saved);
      addToast($t('config.story.saved'), 'success');
      if (hasAccepted && settingsChanged) {
        showConfirm($t('config.story.reconcileAsk'), async () => {
          try {
            await api('POST', '/api/settings/reconcile', saved.story);
            addToast($t('config.story.reconcileStarted'), 'info');
          } catch (e) { addToast(e.message, 'error'); }
        });
      }
    } catch (e) { addToast(e.message, 'error'); }
  }

  // —— 核心数值与硬禁令 CRUD + AI 提炼 ——
  function openRuleForm(rule) {
    showRuleForm = true;
    if (rule) {
      editingRuleID = rule.id;
      ruleName = rule.name || '';
      ruleDescription = rule.description || '';
      ruleTags = rule.tags || '';
    } else {
      editingRuleID = null;
      ruleName = '';
      ruleDescription = '';
      ruleTags = '硬禁令';
    }
  }

  function closeRuleForm() {
    showRuleForm = false;
    editingRuleID = null;
  }

  async function saveRule() {
    if (!ruleName.trim() || !ruleDescription.trim()) {
      addToast('请填写规则标题和具体内容', 'error');
      return;
    }
    const data = {
      name: ruleName.trim(),
      category: 'rule',
      description: ruleDescription.trim(),
      tags: ruleTags.trim(),
    };
    try {
      if (editingRuleID) {
        await api('PUT', '/api/worldview/' + editingRuleID, data);
      } else {
        await api('POST', '/api/worldview', data);
      }
      addToast('核心规则已保存（将自动用于每章 FactCheck 核查）', 'success');
      closeRuleForm();
      settings.set(await api('GET', '/api/settings'));
    } catch (e) { addToast(e.message, 'error'); }
  }

  async function extractRulesByAI() {
    extractingRules = true;
    try {
      const res = await api('POST', '/api/settings/extract-rules');
      if (res.settings) settings.set(res.settings);
      const n = (res.added || []).length;
      if (n > 0) {
        addToast(`AI 已自动提炼并添加 ${n} 条核心规则/禁令`, 'success');
      } else {
        addToast('未发现新的不重复规则，你可以继续手动补充', 'info');
      }
    } catch (e) {
      addToast(e.message, 'error');
    } finally {
      extractingRules = false;
    }
  }

  // —— 角色 CRUD ——
  function openCharForm(char) {
    showCharForm = true;
    if (char) {
      $editingCharID = char.id;
      charName = char.name || '';
      charAge = char.age || '';
      charAppearance = char.appearance || '';
      charPersonality = char.personality || '';
      charBackground = char.background || '';
      charMotivation = char.motivation || '';
      charAbilities = char.abilities || '';
      charNotes = char.notes || '';
    } else {
      $editingCharID = null;
      charName = charAge = charAppearance = charPersonality = charBackground = charMotivation = charAbilities = charNotes = '';
    }
  }

  function closeCharForm() {
    showCharForm = false;
    $editingCharID = null;
  }

  async function saveCharacter() {
    if (!charName.trim()) { addToast($t('config.char.nameRequired'), 'error'); return; }
    const data = { name: charName.trim(), age: charAge, appearance: charAppearance, personality: charPersonality, background: charBackground, motivation: charMotivation, abilities: charAbilities, notes: charNotes };
    try {
      if ($editingCharID) {
        await api('PUT', '/api/characters/' + $editingCharID, data);
      } else {
        await api('POST', '/api/characters', data);
      }
      addToast($t('config.char.saved'), 'success');
      closeCharForm();
      settings.set(await api('GET', '/api/settings'));
    } catch (e) { addToast(e.message, 'error'); }
  }

  async function deleteCharacter(id) {
    showConfirm($t('config.char.deleteConfirm'), async () => {
      try {
        await api('DELETE', '/api/characters/' + id);
        addToast($t('config.char.deleted'), 'success');
        settings.set(await api('GET', '/api/settings'));
      } catch (e) { addToast(e.message, 'error'); }
    });
  }

  async function submitCharacters() {
    if (chars.length === 0) { addToast($t('config.char.noneToSubmit'), 'error'); return; }
    const lines = chars.map(c => `- ${c.name}${c.age ? ', ' + c.age : ''}${c.personality ? ', ' + c.personality : ''}`).join('\n');
    await sendToChat($t('config.char.submitMsg', { n: chars.length, lines }));
    addToast($t('config.char.submitted'), 'success');
  }

  // —— 世界观 CRUD ——
  function openWvForm(item) {
    showWvForm = true;
    if (item) {
      $editingWvID = item.id;
      wvName = item.name || '';
      wvCategory = item.category || 'other';
      wvDescription = item.description || '';
      wvTags = item.tags || '';
    } else {
      $editingWvID = null;
      wvName = ''; wvCategory = 'other'; wvDescription = ''; wvTags = '';
    }
  }

  function closeWvForm() {
    showWvForm = false;
    $editingWvID = null;
  }

  async function saveWorldview() {
    if (!wvName.trim() || !wvDescription.trim()) { addToast($t('config.wv.requiredFields'), 'error'); return; }
    const data = { name: wvName.trim(), category: wvCategory, description: wvDescription.trim(), tags: wvTags };
    try {
      if ($editingWvID) {
        await api('PUT', '/api/worldview/' + $editingWvID, data);
      } else {
        await api('POST', '/api/worldview', data);
      }
      addToast($t('config.wv.saved'), 'success');
      closeWvForm();
      settings.set(await api('GET', '/api/settings'));
    } catch (e) { addToast(e.message, 'error'); }
  }

  async function deleteWorldview(id) {
    showConfirm($t('config.wv.deleteConfirm'), async () => {
      try {
        await api('DELETE', '/api/worldview/' + id);
        addToast($t('config.wv.deleted'), 'success');
        settings.set(await api('GET', '/api/settings'));
      } catch (e) { addToast(e.message, 'error'); }
    });
  }

  async function submitWorldview() {
    if (allWvs.length === 0) { addToast($t('config.wv.noneToSubmit'), 'error'); return; }
    const lines = allWvs.map(w => `- [${catLabels[w.category] || w.category}] ${w.name}: ${w.description}`).join('\n');
    await sendToChat($t('config.wv.submitMsg', { n: allWvs.length, lines }));
    addToast($t('config.wv.submitted'), 'success');
  }

  // —— 组织 CRUD ——
  function openOrgForm(org) {
    showOrgForm = true;
    if (org) {
      editingOrgID = org.id;
      orgName = org.name || '';
      orgType = org.type || '';
      orgDescription = org.description || '';
      orgMembers = [...(org.members || [])];
    } else {
      editingOrgID = null;
      orgName = orgType = orgDescription = '';
      orgMembers = [];
    }
  }

  function closeOrgForm() {
    showOrgForm = false;
    editingOrgID = null;
  }

  async function saveOrganization() {
    if (!orgName.trim()) { addToast($t('config.org.nameRequired'), 'error'); return; }
    const data = { name: orgName.trim(), type: orgType.trim(), description: orgDescription.trim(), members: orgMembers };
    try {
      if (editingOrgID) {
        await api('PUT', '/api/organizations/' + editingOrgID, data);
      } else {
        await api('POST', '/api/organizations', data);
      }
      addToast($t('config.org.saved'), 'success');
      closeOrgForm();
      settings.set(await api('GET', '/api/settings'));
    } catch (e) { addToast(e.message, 'error'); }
  }

  async function deleteOrganization(id) {
    showConfirm($t('config.org.deleteConfirm'), async () => {
      try {
        await api('DELETE', '/api/organizations/' + id);
        addToast($t('config.org.deleted'), 'success');
        settings.set(await api('GET', '/api/settings'));
      } catch (e) { addToast(e.message, 'error'); }
    });
  }

  // —— 副本 / 核心场景 CRUD ——
  function openSceneForm(scene) {
    showSceneForm = true;
    if (scene) {
      editingSceneID = scene.id;
      sceneName = scene.name || '';
      sceneTier = scene.tier || '';
      sceneArcRef = scene.arc_ref || '';
      sceneScale = scene.scale || '';
      sceneRules = scene.rules || '';
      sceneEntities = scene.entities || '';
      sceneRewards = scene.rewards || '';
      sceneTags = scene.tags || '';
      sceneNotes = scene.notes || '';
    } else {
      editingSceneID = null;
      sceneName = sceneTier = sceneArcRef = sceneScale = sceneRules = sceneEntities = sceneRewards = sceneTags = sceneNotes = '';
    }
  }

  function closeSceneForm() {
    showSceneForm = false;
    editingSceneID = null;
  }

  function toggleSceneDetail(id) {
    expandedSceneIds = { ...expandedSceneIds, [id]: !expandedSceneIds[id] };
  }

  async function saveScene() {
    if (!sceneName.trim()) { addToast($t('config.scene.nameRequired'), 'error'); return; }
    const data = {
      name: sceneName.trim(),
      tier: sceneTier.trim(),
      arc_ref: sceneArcRef.trim(),
      scale: sceneScale.trim(),
      rules: sceneRules.trim(),
      entities: sceneEntities.trim(),
      rewards: sceneRewards.trim(),
      tags: sceneTags.trim(),
      notes: sceneNotes.trim(),
    };
    try {
      if (editingSceneID) {
        await api('PUT', '/api/scenes/' + editingSceneID, data);
      } else {
        await api('POST', '/api/scenes', data);
      }
      addToast($t('config.scene.saved'), 'success');
      closeSceneForm();
      settings.set(await api('GET', '/api/settings'));
    } catch (e) { addToast(e.message, 'error'); }
  }

  async function deleteScene(id) {
    showConfirm($t('config.scene.deleteConfirm'), async () => {
      try {
        await api('DELETE', '/api/scenes/' + id);
        addToast($t('config.scene.deleted'), 'success');
        settings.set(await api('GET', '/api/settings'));
      } catch (e) { addToast(e.message, 'error'); }
    });
  }

  async function sendSceneToChat(s) {
    const parts = [`请结合当前项目设定与故事进度，帮我细化或检查副本/核心场景《${s.name}》`];
    if (s.tier) parts.push(`阶位/类型：${s.tier}`);
    if (s.arc_ref) parts.push(`关联卷章：${s.arc_ref}`);
    if (s.scale) parts.push(`空间结构：${s.scale}`);
    if (s.rules) parts.push(`核心规则与出口：${s.rules}`);
    if (s.entities) parts.push(`怪物与角色：${s.entities}`);
    if (s.rewards) parts.push(`产出与资源：${s.rewards}`);
    await sendToChat(parts.join('\n'));
    addToast($t('config.scene.sentToAI'), 'success');
  }

  // —— 关系 CRUD ——
  function parseEntityKey(key) {
    const idx = key.indexOf(':');
    return { type: key.slice(0, idx), id: key.slice(idx + 1) };
  }

  function openRelForm(rel) {
    showRelForm = true;
    if (rel) {
      editingRelID = rel.id;
      relSource = rel.source_type + ':' + rel.source_id;
      relTarget = rel.target_type + ':' + rel.target_id;
      relLabel = rel.label || '';
    } else {
      editingRelID = null;
      relSource = '';
      relTarget = '';
      relLabel = '';
    }
  }

  function closeRelForm() {
    showRelForm = false;
    editingRelID = null;
  }

  async function saveRelation() {
    if (!relSource || !relTarget) { addToast($t('config.rel.bothRequired'), 'error'); return; }
    if (relSource === relTarget) { addToast($t('config.rel.sameEntity'), 'error'); return; }
    if (!relLabel.trim()) { addToast($t('config.rel.labelRequired'), 'error'); return; }
    const s = parseEntityKey(relSource);
    const tt = parseEntityKey(relTarget);
    const data = { source_id: s.id, source_type: s.type, target_id: tt.id, target_type: tt.type, label: relLabel.trim() };
    try {
      if (editingRelID) {
        await api('PUT', '/api/relations/' + editingRelID, data);
      } else {
        await api('POST', '/api/relations', data);
      }
      addToast($t('config.rel.saved'), 'success');
      closeRelForm();
      settings.set(await api('GET', '/api/settings'));
    } catch (e) { addToast(e.message, 'error'); }
  }

  async function deleteRelation(id) {
    showConfirm($t('config.rel.deleteConfirm'), async () => {
      try {
        await api('DELETE', '/api/relations/' + id);
        addToast($t('config.rel.deleted'), 'success');
        settings.set(await api('GET', '/api/settings'));
      } catch (e) { addToast(e.message, 'error'); }
    });
  }
</script>

<input
  bind:this={settingsFileInput}
  type="file"
  class="hidden"
  multiple
  accept=".txt,.md,.markdown,.json,.csv,.yaml,.yml,.docx"
  on:change={handleSettingsFilesSelected}
/>

<div class="space-y-3">
  <div class="flex items-center justify-between flex-wrap gap-2 px-1">
    <div>
      <h2 class="text-base font-semibold">小说设定与核查规则</h2>
      <p class="text-xs text-base-content/50">支持「手写 / AI 从当前设定提炼 / AI 阅读文件提炼总结」三种方式；API 与字数配置请前往「配置」页。</p>
    </div>
    <div class="flex items-center gap-1.5">
      <button
        class="btn btn-accent btn-xs"
        on:click={() => triggerSettingsFileUpload('all')}
        disabled={$taskRunning || extractingRules || parsingSettingsFile}
        title="可一次多选上传 Characters / Worldbuilding / Mechanics 等文件，AI 自动拆解归类到规则、角色、世界观和组织"
      >
        {#if parsingSettingsFile && settingsFileScope === 'all'}
          <span class="loading loading-spinner loading-xs"></span>正在解析文件...
        {:else}
          📥 上传设定文件自动解析（支持多选）
        {/if}
      </button>
      <button class="btn btn-ghost btn-xs" on:click={() => navigate('config')}>⚙️ 前往配置页</button>
    </div>
  </div>

  <!-- 核心数值与硬禁令（FactCheck 核查依据） -->
  <div class="card bg-base-200 border border-primary/25 shadow-sm">
    <div class="card-body p-4 gap-2">
      <div class="flex items-center justify-between flex-wrap gap-2">
        <div>
          <h3 class="card-title text-base">🛡️ 核心数值与硬禁令 <span class="text-xs font-normal text-base-content/50">({coreRules.length} 条)</span></h3>
          <p class="text-xs text-base-content/55">这里列出的每条规则都会在<strong>每章写完后自动作为 FactCheck 事实核查的依据</strong>逐条检查，违背将自动打回重写或告警。</p>
        </div>
        <div class="flex flex-wrap gap-1.5">
          <button
            class="btn btn-accent btn-xs"
            on:click={() => triggerSettingsFileUpload('rules')}
            disabled={$taskRunning || extractingRules || parsingSettingsFile}
            title="上传数值/机制/设定文件，由 AI 阅读后专门提炼核心数值边界与硬禁令"
          >
            {#if parsingSettingsFile && settingsFileScope === 'rules'}
              <span class="loading loading-spinner loading-xs"></span>提炼中...
            {:else}
              📄 上传文件提炼规则
            {/if}
          </button>
          <button
            class="btn btn-secondary btn-xs"
            on:click={extractRulesByAI}
            disabled={$taskRunning || extractingRules || parsingSettingsFile}
            title="根据当前页面已有的故事梗概、角色、世界观与大纲自动总结核心数值边界和禁令"
          >
            {#if extractingRules}
              <span class="loading loading-spinner loading-xs"></span>提炼中...
            {:else}
              ✨ AI 从当前设定提炼
            {/if}
          </button>
          <button class="btn btn-primary btn-xs" on:click={() => openRuleForm(null)} disabled={$taskRunning || extractingRules || parsingSettingsFile}>
            + 手写添加
          </button>
          {#if coreRules.length > 0}
            {#if batchMode.rules}
              <button class="btn btn-ghost btn-xs" on:click={() => toggleSelectAll('rules', coreRules)}>全选</button>
              <button class="btn btn-error btn-xs" disabled={selectedIds.rules.length === 0} on:click={() => batchDeleteSettings('rules', 'worldview')}>🗑 删除 ({selectedIds.rules.length})</button>
            {/if}
            <button class="btn btn-ghost btn-xs" on:click={() => toggleBatchMode('rules')}>{batchMode.rules ? '取消批量' : '☑️ 批量删除'}</button>
          {/if}
        </div>
      </div>

      {#if coreRules.length === 0}
        <p class="text-xs text-base-content/45 py-2">暂无核心规则或硬禁令。你可以点击右上角「✨ AI 总结提炼规则」，或「+ 手动添加规则/禁令」。</p>
      {:else}
        <div class="space-y-1.5">
          {#each coreRules as r, idx}
            <div class="flex items-start gap-2.5 bg-base-300 rounded-lg p-2.5 group">
              {#if batchMode.rules}
                <input type="checkbox" class="checkbox checkbox-xs mt-1 shrink-0" bind:group={selectedIds.rules} value={r.id} />
              {/if}
              <span class="badge badge-xs badge-primary mt-1 shrink-0">#{idx + 1}</span>
              <div class="flex-1 min-w-0">
                <div class="text-sm font-medium flex items-center gap-1.5 flex-wrap">
                  <span>{r.name}</span>
                  {#if r.tags}
                    <span class="badge badge-xs badge-outline">{r.tags}</span>
                  {/if}
                </div>
                <div class="text-xs text-base-content/70 mt-0.5 whitespace-pre-wrap">{r.description}</div>
              </div>
              <div class="flex gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity shrink-0">
                <button class="btn btn-ghost btn-xs px-1" on:click={() => openRuleForm(r)} disabled={$taskRunning}>{$t('common.edit')}</button>
                <button class="btn btn-ghost btn-xs px-1 text-error" on:click={() => deleteWorldview(r.id)} disabled={$taskRunning}>{$t('common.delete')}</button>
              </div>
            </div>
          {/each}
        </div>
      {/if}

      {#if showRuleForm}
        <div class="bg-base-300 rounded-lg p-3 space-y-2 mt-1">
          <div class="grid grid-cols-2 gap-2">
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">规则 / 禁令标题</span>
              <input type="text" class="input input-sm w-full" bind:value={ruleName} placeholder="如：跨阶战力上限 / 禁术代价" disabled={$taskRunning} />
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">标签（可选）</span>
              <input type="text" class="input input-sm w-full" bind:value={ruleTags} placeholder="如：数值、战力、禁令" disabled={$taskRunning} />
            </div>
          </div>
          <div>
            <span class="text-xs text-base-content/50 mb-0.5 block">具体条款（写清楚不可违背的条件或数值边界）</span>
            <textarea class="textarea textarea-sm w-full h-16 text-sm" bind:value={ruleDescription} placeholder="如：三阶以下不可正面击杀五阶；每次使用「血契」必须永久扣除 10 年寿元。" disabled={$taskRunning}></textarea>
          </div>
          <div class="flex gap-1.5">
            <button class="btn btn-success btn-xs" on:click={saveRule} disabled={$taskRunning}>{$t('common.save')}</button>
            <button class="btn btn-ghost btn-xs" on:click={closeRuleForm}>{$t('common.cancel')}</button>
          </div>
        </div>
      {/if}
    </div>
  </div>

  <!-- Story Synopsis -->
  <div class="card bg-base-200 shadow-sm">
    <div class="card-body p-4 gap-2">
      <h3 class="card-title text-base">{$t('config.synopsis.title')}</h3>
      <textarea class="textarea w-full h-40 text-base" bind:value={localStoryCfg.story_synopsis} placeholder={$t('config.synopsis.placeholder')} disabled={$taskRunning}></textarea>
      <div class="flex justify-end">
        <button class="btn btn-primary btn-xs" on:click={saveStorySynopsis} disabled={$taskRunning}>{$t('common.save')}</button>
      </div>
    </div>
  </div>

  <!-- Characters -->
  <div class="card bg-base-200 shadow-sm">
    <div class="card-body p-4 gap-2">
      <!-- svelte-ignore a11y-click-events-have-key-events -->
      <!-- svelte-ignore a11y-no-static-element-interactions -->
      <div class="flex justify-between items-center cursor-pointer select-none" on:click={() => charCollapse = !charCollapse}>
        <h3 class="card-title text-base">{$t('config.char.title')} <span class="text-xs font-normal text-base-content/40">({chars.length})</span></h3>
        <svg class="w-4 h-4 text-base-content/40 transition-transform" class:rotate-180={charCollapse} viewBox="0 0 20 20" fill="currentColor"><path fill-rule="evenodd" d="M5.23 7.21a.75.75 0 011.06.02L10 11.168l3.71-3.938a.75.75 0 111.08 1.04l-4.25 4.5a.75.75 0 01-1.08 0l-4.25-4.5a.75.75 0 01.02-1.06z" clip-rule="evenodd"/></svg>
      </div>
      {#if !charCollapse}
        <div class="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-2">
          {#if chars.length === 0}
            <p class="text-xs text-base-content/40 col-span-full py-2">{$t('config.char.empty')}</p>
          {:else}
            {#each chars as c}
              <div class="flex items-start gap-2.5 bg-base-300 rounded-lg p-2.5 group">
                {#if batchMode.characters}
                  <input type="checkbox" class="checkbox checkbox-xs mt-2 shrink-0" bind:group={selectedIds.characters} value={c.id} />
                {/if}
                <div class="w-8 h-8 rounded-full bg-primary/20 text-primary flex items-center justify-center text-xs font-bold shrink-0">{stripNameMarks(c.name)[0]}</div>
                <div class="flex-1 min-w-0">
                  <div class="text-sm font-medium truncate">{stripNameMarks(c.name)}</div>
                  <div class="text-xs text-base-content/40 line-clamp-1">{c.personality || c.background || c.age || ''}</div>
                </div>
                <div class="flex gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity shrink-0">
                  <button class="btn btn-ghost btn-xs px-1" on:click={() => openCharForm(c)} disabled={$taskRunning}>{$t('common.edit')}</button>
                  <button class="btn btn-ghost btn-xs px-1 text-error" on:click={() => deleteCharacter(c.id)} disabled={$taskRunning}>{$t('common.delete')}</button>
                </div>
              </div>
            {/each}
          {/if}
        </div>

        {#if showCharForm}
          <div class="bg-base-300 rounded-lg p-3 space-y-2 mt-1">
            <div class="grid grid-cols-2 gap-x-3 gap-y-1.5">
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.char.name')}</span>
                <input type="text" class="input input-sm w-full" bind:value={charName} disabled={$taskRunning} />
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.char.age')}</span>
                <input type="text" class="input input-sm w-full" bind:value={charAge} disabled={$taskRunning} />
              </div>
            </div>
            <div class="grid grid-cols-2 gap-x-3 gap-y-1.5">
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.char.appearance')}</span>
                <textarea class="textarea textarea-sm w-full h-14 text-sm" bind:value={charAppearance} disabled={$taskRunning}></textarea>
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.char.personality')}</span>
                <textarea class="textarea textarea-sm w-full h-14 text-sm" bind:value={charPersonality} disabled={$taskRunning}></textarea>
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.char.background')}</span>
                <textarea class="textarea textarea-sm w-full h-14 text-sm" bind:value={charBackground} disabled={$taskRunning}></textarea>
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.char.motivation')}</span>
                <textarea class="textarea textarea-sm w-full h-14 text-sm" bind:value={charMotivation} disabled={$taskRunning}></textarea>
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.char.abilities')}</span>
                <textarea class="textarea textarea-sm w-full h-14 text-sm" bind:value={charAbilities} disabled={$taskRunning}></textarea>
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.char.notes')}</span>
                <textarea class="textarea textarea-sm w-full h-14 text-sm" bind:value={charNotes} disabled={$taskRunning}></textarea>
              </div>
            </div>
            <div class="flex gap-1.5">
              <button class="btn btn-success btn-xs" on:click={saveCharacter} disabled={$taskRunning}>{$t('config.char.save')}</button>
              <button class="btn btn-ghost btn-xs" on:click={closeCharForm}>{$t('common.cancel')}</button>
            </div>
          </div>
        {/if}

        <div class="flex gap-1.5 flex-wrap items-center">
          <button class="btn btn-primary btn-xs" on:click={() => openCharForm(null)} disabled={$taskRunning}>{$t('config.char.create')}</button>
          {#if chars.length > 0}
            <button class="btn btn-accent btn-xs" on:click={submitCharacters} disabled={$taskRunning}>{$t('config.char.submit')}</button>
            {#if batchMode.characters}
              <button class="btn btn-ghost btn-xs" on:click={() => toggleSelectAll('characters', chars)}>全选</button>
              <button class="btn btn-error btn-xs" disabled={selectedIds.characters.length === 0} on:click={() => batchDeleteSettings('characters', 'characters')}>🗑 删除 ({selectedIds.characters.length})</button>
            {/if}
            <button class="btn btn-ghost btn-xs" on:click={() => toggleBatchMode('characters')}>{batchMode.characters ? '取消批量' : '☑️ 批量删除'}</button>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  <!-- Scenes / Domains -->
  <div class="card bg-base-200 shadow-sm">
    <div class="card-body p-4 gap-2">
      <!-- svelte-ignore a11y-click-events-have-key-events -->
      <!-- svelte-ignore a11y-no-static-element-interactions -->
      <div class="flex justify-between items-center cursor-pointer select-none" on:click={() => sceneCollapse = !sceneCollapse}>
        <div>
          <h3 class="card-title text-base">🗺️ {$t('config.scene.title')} <span class="text-xs font-normal text-base-content/40">({scenes.length})</span></h3>
          <p class="text-xs text-base-content/50 mt-0.5">{$t('config.scene.subtitle')}</p>
        </div>
        <svg class="w-4 h-4 text-base-content/40 transition-transform shrink-0" class:rotate-180={sceneCollapse} viewBox="0 0 20 20" fill="currentColor"><path fill-rule="evenodd" d="M5.23 7.21a.75.75 0 011.06.02L10 11.168l3.71-3.938a.75.75 0 111.08 1.04l-4.25 4.5a.75.75 0 01-1.08 0l-4.25-4.5a.75.75 0 01.02-1.06z" clip-rule="evenodd"/></svg>
      </div>
      {#if !sceneCollapse}
        <div class="grid grid-cols-1 lg:grid-cols-2 gap-2.5">
          {#if scenes.length === 0}
            <p class="text-xs text-base-content/40 col-span-full py-2">{$t('config.scene.empty')}</p>
          {:else}
            {#each scenes as s}
              <div class="bg-base-300 rounded-lg p-3 flex flex-col gap-2 group border border-base-content/5">
                <div class="flex items-start gap-2.5">
                  {#if batchMode.scenes}
                    <input type="checkbox" class="checkbox checkbox-xs mt-1.5 shrink-0" bind:group={selectedIds.scenes} value={s.id} />
                  {/if}
                  <div class="w-8 h-8 rounded-lg bg-secondary/20 text-secondary flex items-center justify-center text-xs font-bold shrink-0">🗺️</div>
                  <div class="flex-1 min-w-0">
                    <div class="flex items-center gap-1.5 flex-wrap">
                      <span class="text-sm font-semibold">{s.name}</span>
                      {#if s.tier}
                        <span class="badge badge-xs badge-secondary badge-outline">{s.tier}</span>
                      {/if}
                    </div>
                    {#if s.arc_ref}
                      <div class="text-xs text-primary/80 mt-0.5 truncate">{s.arc_ref}</div>
                    {/if}
                  </div>
                  <div class="flex gap-0.5 shrink-0">
                    <button class="btn btn-ghost btn-xs px-1.5" on:click={() => toggleSceneDetail(s.id)}>
                      {expandedSceneIds[s.id] ? $t('config.scene.collapse') : $t('config.scene.expand')}
                    </button>
                    <button class="btn btn-ghost btn-xs px-1.5" on:click={() => sendSceneToChat(s)} disabled={$taskRunning} title={$t('config.scene.sendToAI')}>💬</button>
                    <button class="btn btn-ghost btn-xs px-1.5" on:click={() => openSceneForm(s)} disabled={$taskRunning}>{$t('common.edit')}</button>
                    <button class="btn btn-ghost btn-xs px-1.5 text-error" on:click={() => deleteScene(s.id)} disabled={$taskRunning}>{$t('common.delete')}</button>
                  </div>
                </div>

                {#if !expandedSceneIds[s.id]}
                  {#if s.scale || s.rules}
                    <div class="text-xs text-base-content/65 line-clamp-2 leading-relaxed">
                      {s.scale || s.rules}
                    </div>
                  {/if}
                {:else}
                  <div class="space-y-1.5 text-xs text-base-content/80 bg-base-200/70 rounded p-2.5">
                    {#if s.scale}
                      <div><span class="font-medium text-base-content/60">{$t('config.scene.scale')}：</span><span class="whitespace-pre-wrap">{s.scale}</span></div>
                    {/if}
                    {#if s.rules}
                      <div><span class="font-medium text-base-content/60">{$t('config.scene.rules')}：</span><span class="whitespace-pre-wrap">{s.rules}</span></div>
                    {/if}
                    {#if s.entities}
                      <div><span class="font-medium text-base-content/60">{$t('config.scene.entities')}：</span><span class="whitespace-pre-wrap">{s.entities}</span></div>
                    {/if}
                    {#if s.rewards}
                      <div><span class="font-medium text-base-content/60">{$t('config.scene.rewards')}：</span><span class="whitespace-pre-wrap">{s.rewards}</span></div>
                    {/if}
                    {#if s.notes}
                      <div><span class="font-medium text-base-content/60">{$t('config.scene.notes')}：</span><span class="whitespace-pre-wrap">{s.notes}</span></div>
                    {/if}
                  </div>
                {/if}

                {#if s.tags}
                  <div class="flex flex-wrap gap-1">
                    {#each s.tags.split(/[,，、;/]/).map(x => x.trim()).filter(Boolean) as tag}
                      <span class="badge badge-xs badge-ghost text-base-content/60">#{tag}</span>
                    {/each}
                  </div>
                {/if}
              </div>
            {/each}
          {/if}
        </div>

        {#if showSceneForm}
          <div class="bg-base-300 rounded-lg p-3 space-y-2 mt-1">
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-x-3 gap-y-1.5">
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.scene.name')}</span>
                <input type="text" class="input input-sm w-full" bind:value={sceneName} placeholder={$t('config.scene.name.placeholder')} disabled={$taskRunning} />
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.scene.tier')}</span>
                <input type="text" class="input input-sm w-full" bind:value={sceneTier} placeholder={$t('config.scene.tier.placeholder')} disabled={$taskRunning} />
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.scene.arcRef')}</span>
                <input type="text" class="input input-sm w-full" bind:value={sceneArcRef} placeholder={$t('config.scene.arcRef.placeholder')} disabled={$taskRunning} />
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.scene.tags')}</span>
                <input type="text" class="input input-sm w-full" bind:value={sceneTags} placeholder={$t('config.scene.tags.placeholder')} disabled={$taskRunning} />
              </div>
            </div>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-x-3 gap-y-1.5">
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.scene.scale')}</span>
                <textarea class="textarea textarea-sm w-full h-20 text-sm" bind:value={sceneScale} disabled={$taskRunning}></textarea>
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.scene.rules')}</span>
                <textarea class="textarea textarea-sm w-full h-20 text-sm" bind:value={sceneRules} disabled={$taskRunning}></textarea>
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.scene.entities')}</span>
                <textarea class="textarea textarea-sm w-full h-20 text-sm" bind:value={sceneEntities} disabled={$taskRunning}></textarea>
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.scene.rewards')}</span>
                <textarea class="textarea textarea-sm w-full h-20 text-sm" bind:value={sceneRewards} disabled={$taskRunning}></textarea>
              </div>
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.scene.notes')}</span>
              <textarea class="textarea textarea-sm w-full h-14 text-sm" bind:value={sceneNotes} disabled={$taskRunning}></textarea>
            </div>
            <div class="flex gap-1.5">
              <button class="btn btn-success btn-xs" on:click={saveScene} disabled={$taskRunning}>{$t('config.scene.save')}</button>
              <button class="btn btn-ghost btn-xs" on:click={closeSceneForm}>{$t('common.cancel')}</button>
            </div>
          </div>
        {/if}

        <div class="flex gap-1.5 flex-wrap items-center">
          <button class="btn btn-primary btn-xs" on:click={() => openSceneForm(null)} disabled={$taskRunning}>{$t('config.scene.create')}</button>
          {#if scenes.length > 0}
            {#if batchMode.scenes}
              <button class="btn btn-ghost btn-xs" on:click={() => toggleSelectAll('scenes', scenes)}>全选</button>
              <button class="btn btn-error btn-xs" disabled={selectedIds.scenes.length === 0} on:click={() => batchDeleteSettings('scenes', 'scenes')}>🗑 删除 ({selectedIds.scenes.length})</button>
            {/if}
            <button class="btn btn-ghost btn-xs" on:click={() => toggleBatchMode('scenes')}>{batchMode.scenes ? '取消批量' : '☑️ 批量删除'}</button>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  <!-- Worldview -->
  <div class="card bg-base-200 shadow-sm">
    <div class="card-body p-4 gap-2">
      <!-- svelte-ignore a11y-click-events-have-key-events -->
      <!-- svelte-ignore a11y-no-static-element-interactions -->
      <div class="flex justify-between items-center cursor-pointer select-none" on:click={() => wvCollapse = !wvCollapse}>
        <h3 class="card-title text-base">{$t('config.wv.title')} <span class="text-xs font-normal text-base-content/40">({filteredWvs.length})</span></h3>
        <svg class="w-4 h-4 text-base-content/40 transition-transform" class:rotate-180={wvCollapse} viewBox="0 0 20 20" fill="currentColor"><path fill-rule="evenodd" d="M5.23 7.21a.75.75 0 011.06.02L10 11.168l3.71-3.938a.75.75 0 111.08 1.04l-4.25 4.5a.75.75 0 01-1.08 0l-4.25-4.5a.75.75 0 01.02-1.06z" clip-rule="evenodd"/></svg>
      </div>
      {#if !wvCollapse}
        <div class="tabs tabs-box tabs-xs bg-base-300 w-fit">
          {#each wvTabs as [cat, label]}
            <button class="tab tab-xs {$wvFilter === cat ? 'tab-active' : ''}" on:click={() => wvFilter.set(cat)}>
              {label}
            </button>
          {/each}
        </div>

        <div class="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-2">
          {#if filteredWvs.length === 0}
            <p class="text-xs text-base-content/40 col-span-full py-2">{$t('config.wv.empty')}</p>
          {:else}
            {#each filteredWvs as w}
              <div class="flex items-start gap-2.5 bg-base-300 rounded-lg p-2.5 group">
                {#if batchMode.worldview}
                  <input type="checkbox" class="checkbox checkbox-xs mt-2 shrink-0" bind:group={selectedIds.worldview} value={w.id} />
                {/if}
                <div class="w-8 h-8 rounded-lg bg-accent/20 text-accent flex items-center justify-center text-xs font-bold shrink-0">{w.name[0]}</div>
                <div class="flex-1 min-w-0">
                  <div class="text-sm font-medium truncate">{w.name} <span class="text-xs font-normal text-base-content/30">[{catLabels[w.category] || w.category}]</span></div>
                  <div class="text-xs text-base-content/40 line-clamp-1">{w.description}</div>
                </div>
                <div class="flex gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity shrink-0">
                  <button class="btn btn-ghost btn-xs px-1" on:click={() => openWvForm(w)} disabled={$taskRunning}>{$t('common.edit')}</button>
                  <button class="btn btn-ghost btn-xs px-1 text-error" on:click={() => deleteWorldview(w.id)} disabled={$taskRunning}>{$t('common.delete')}</button>
                </div>
              </div>
            {/each}
          {/if}
        </div>

        {#if showWvForm}
          <div class="bg-base-300 rounded-lg p-3 space-y-2 mt-1">
            <div class="grid grid-cols-2 gap-x-3 gap-y-1.5">
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.wv.name')}</span>
                <input type="text" class="input input-sm w-full" bind:value={wvName} disabled={$taskRunning} />
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.wv.category')}</span>
                <select class="select select-sm w-full" bind:value={wvCategory} disabled={$taskRunning}>
                  <option value="geography">{$t('config.wv.cat.geography')}</option>
                  <option value="faction">{$t('config.wv.cat.faction')}</option>
                  <option value="rule">{$t('config.wv.cat.rule')}</option>
                  <option value="history">{$t('config.wv.cat.history')}</option>
                  <option value="other">{$t('config.wv.cat.other')}</option>
                </select>
              </div>
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.wv.description')}</span>
              <textarea class="textarea textarea-sm w-full h-16 text-sm" bind:value={wvDescription} disabled={$taskRunning}></textarea>
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.wv.tags')}</span>
              <input type="text" class="input input-sm w-full" bind:value={wvTags} placeholder={$t('config.wv.tags.placeholder')} disabled={$taskRunning} />
            </div>
            <div class="flex gap-1.5">
              <button class="btn btn-success btn-xs" on:click={saveWorldview} disabled={$taskRunning}>{$t('common.save')}</button>
              <button class="btn btn-ghost btn-xs" on:click={closeWvForm}>{$t('common.cancel')}</button>
            </div>
          </div>
        {/if}

        <div class="flex gap-1.5 flex-wrap items-center">
          <button class="btn btn-primary btn-xs" on:click={() => openWvForm(null)} disabled={$taskRunning}>{$t('config.wv.create')}</button>
          {#if allWvs.length > 0}
            <button class="btn btn-accent btn-xs" on:click={submitWorldview} disabled={$taskRunning}>{$t('config.wv.submit')}</button>
          {/if}
          {#if filteredWvs.length > 0}
            {#if batchMode.worldview}
              <button class="btn btn-ghost btn-xs" on:click={() => toggleSelectAll('worldview', filteredWvs)}>全选</button>
              <button class="btn btn-error btn-xs" disabled={selectedIds.worldview.length === 0} on:click={() => batchDeleteSettings('worldview', 'worldview')}>🗑 删除 ({selectedIds.worldview.length})</button>
            {/if}
            <button class="btn btn-ghost btn-xs" on:click={() => toggleBatchMode('worldview')}>{batchMode.worldview ? '取消批量' : '☑️ 批量删除'}</button>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  <!-- Organizations -->
  <div class="card bg-base-200 shadow-sm">
    <div class="card-body p-4 gap-2">
      <!-- svelte-ignore a11y-click-events-have-key-events -->
      <!-- svelte-ignore a11y-no-static-element-interactions -->
      <div class="flex justify-between items-center cursor-pointer select-none" on:click={() => orgCollapse = !orgCollapse}>
        <h3 class="card-title text-base">{$t('config.org.title')} <span class="text-xs font-normal text-base-content/40">({orgs.length})</span></h3>
        <svg class="w-4 h-4 text-base-content/40 transition-transform" class:rotate-180={orgCollapse} viewBox="0 0 20 20" fill="currentColor"><path fill-rule="evenodd" d="M5.23 7.21a.75.75 0 011.06.02L10 11.168l3.71-3.938a.75.75 0 111.08 1.04l-4.25 4.5a.75.75 0 01-1.08 0l-4.25-4.5a.75.75 0 01.02-1.06z" clip-rule="evenodd"/></svg>
      </div>
      {#if !orgCollapse}
        <div class="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-2">
          {#if orgs.length === 0}
            <p class="text-xs text-base-content/40 col-span-full py-2">{$t('config.org.empty')}</p>
          {:else}
            {#each orgs as o}
              <div class="flex items-start gap-2.5 bg-base-300 rounded-lg p-2.5 group">
                {#if batchMode.organizations}
                  <input type="checkbox" class="checkbox checkbox-xs mt-2 shrink-0" bind:group={selectedIds.organizations} value={o.id} />
                {/if}
                <div class="w-8 h-8 rounded-lg bg-warning/20 text-warning flex items-center justify-center text-xs font-bold shrink-0">{o.name[0]}</div>
                <div class="flex-1 min-w-0">
                  <div class="text-sm font-medium truncate">{o.name} {#if o.type}<span class="text-xs font-normal text-base-content/30">[{o.type}]</span>{/if}</div>
                  <div class="text-xs text-base-content/40 line-clamp-1">{o.description || ''}</div>
                  {#if (o.members || []).length > 0}
                    <div class="text-xs text-base-content/35 line-clamp-1 mt-0.5">{$t('config.org.membersList', { names: (o.members || []).map(id => nameById[id] || id).join(', ') })}</div>
                  {/if}
                </div>
                <div class="flex gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity shrink-0">
                  <button class="btn btn-ghost btn-xs px-1" on:click={() => openOrgForm(o)} disabled={$taskRunning}>{$t('common.edit')}</button>
                  <button class="btn btn-ghost btn-xs px-1 text-error" on:click={() => deleteOrganization(o.id)} disabled={$taskRunning}>{$t('common.delete')}</button>
                </div>
              </div>
            {/each}
          {/if}
        </div>

        {#if showOrgForm}
          <div class="bg-base-300 rounded-lg p-3 space-y-2 mt-1">
            <div class="grid grid-cols-2 gap-x-3 gap-y-1.5">
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.org.name')}</span>
                <input type="text" class="input input-sm w-full" bind:value={orgName} disabled={$taskRunning} />
              </div>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.org.type')}</span>
                <input type="text" class="input input-sm w-full" bind:value={orgType} placeholder={$t('config.org.type.placeholder')} disabled={$taskRunning} />
              </div>
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.org.description')}</span>
              <textarea class="textarea textarea-sm w-full h-16 text-sm" bind:value={orgDescription} disabled={$taskRunning}></textarea>
            </div>
            {#if chars.length > 0}
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.org.members')}</span>
                <div class="flex flex-wrap gap-x-3 gap-y-1">
                  {#each chars as c}
                    <label class="flex items-center gap-1 cursor-pointer text-sm">
                      <input type="checkbox" class="checkbox checkbox-xs" bind:group={orgMembers} value={c.id} disabled={$taskRunning} />
                      {c.name}
                    </label>
                  {/each}
                </div>
              </div>
            {/if}
            <div class="flex gap-1.5">
              <button class="btn btn-success btn-xs" on:click={saveOrganization} disabled={$taskRunning}>{$t('config.org.save')}</button>
              <button class="btn btn-ghost btn-xs" on:click={closeOrgForm}>{$t('common.cancel')}</button>
            </div>
          </div>
        {/if}

        <div class="flex gap-1.5 flex-wrap items-center">
          <button class="btn btn-primary btn-xs" on:click={() => openOrgForm(null)} disabled={$taskRunning}>{$t('config.org.create')}</button>
          {#if orgs.length > 0}
            {#if batchMode.organizations}
              <button class="btn btn-ghost btn-xs" on:click={() => toggleSelectAll('organizations', orgs)}>全选</button>
              <button class="btn btn-error btn-xs" disabled={selectedIds.organizations.length === 0} on:click={() => batchDeleteSettings('organizations', 'organizations')}>🗑 删除 ({selectedIds.organizations.length})</button>
            {/if}
            <button class="btn btn-ghost btn-xs" on:click={() => toggleBatchMode('organizations')}>{batchMode.organizations ? '取消批量' : '☑️ 批量删除'}</button>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  <!-- Relations -->
  <div class="card bg-base-200 shadow-sm">
    <div class="card-body p-4 gap-2">
      <!-- svelte-ignore a11y-click-events-have-key-events -->
      <!-- svelte-ignore a11y-no-static-element-interactions -->
      <div class="flex justify-between items-center cursor-pointer select-none" on:click={() => relCollapse = !relCollapse}>
        <h3 class="card-title text-base">{$t('config.rel.title')} <span class="text-xs font-normal text-base-content/40">({rels.length})</span></h3>
        <svg class="w-4 h-4 text-base-content/40 transition-transform" class:rotate-180={relCollapse} viewBox="0 0 20 20" fill="currentColor"><path fill-rule="evenodd" d="M5.23 7.21a.75.75 0 011.06.02L10 11.168l3.71-3.938a.75.75 0 111.08 1.04l-4.25 4.5a.75.75 0 01-1.08 0l-4.25-4.5a.75.75 0 01.02-1.06z" clip-rule="evenodd"/></svg>
      </div>
      {#if !relCollapse}
        <div class="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-2">
          {#if rels.length === 0}
            <p class="text-xs text-base-content/40 col-span-full py-2">{$t('config.rel.empty')}</p>
          {:else}
            {#each rels as r}
              <div class="flex flex-col gap-1.5 bg-base-300 rounded-lg p-2.5 group">
                <div class="flex items-start justify-between gap-2">
                  <div class="flex items-center gap-1.5 flex-wrap min-w-0 text-sm">
                    {#if batchMode.relations}
                      <input type="checkbox" class="checkbox checkbox-xs shrink-0" bind:group={selectedIds.relations} value={r.id} />
                    {/if}
                    <span class="font-medium break-words">{entityIcons[r.source_type] || ''} {nameById[r.source_id] || r.source_id}</span>
                    <span class="text-base-content/40">→</span>
                    <span class="font-medium break-words">{entityIcons[r.target_type] || ''} {nameById[r.target_id] || r.target_id}</span>
                  </div>
                  <div class="flex gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity shrink-0">
                    <button class="btn btn-ghost btn-xs px-1" on:click={() => openRelForm(r)} disabled={$taskRunning}>{$t('common.edit')}</button>
                    <button class="btn btn-ghost btn-xs px-1 text-error" on:click={() => deleteRelation(r.id)} disabled={$taskRunning}>{$t('common.delete')}</button>
                  </div>
                </div>
                {#if r.label}
                  <div>
                    <span class="inline-block rounded-md bg-secondary text-secondary-content px-2 py-0.5 text-xs leading-snug whitespace-normal break-words max-w-full">{r.label}</span>
                  </div>
                {/if}
              </div>
            {/each}
          {/if}
        </div>

        {#if showRelForm}
          <div class="bg-base-300 rounded-lg p-3 space-y-2 mt-1">
            <div class="grid grid-cols-[1fr_auto_1fr] gap-2 items-end">
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.rel.source')}</span>
                <select class="select select-sm w-full" bind:value={relSource} disabled={$taskRunning}>
                  <option value="" disabled>{$t('config.rel.entityHint')}</option>
                  {#each entityOptions as opt}
                    <option value={opt.key}>{opt.label}</option>
                  {/each}
                </select>
              </div>
              <span class="text-base-content/40 pb-1.5">→</span>
              <div>
                <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.rel.target')}</span>
                <select class="select select-sm w-full" bind:value={relTarget} disabled={$taskRunning}>
                  <option value="" disabled>{$t('config.rel.entityHint')}</option>
                  {#each entityOptions as opt}
                    <option value={opt.key}>{opt.label}</option>
                  {/each}
                </select>
              </div>
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.rel.label')}</span>
              <input type="text" class="input input-sm w-full" bind:value={relLabel} placeholder={$t('config.rel.label.placeholder')} disabled={$taskRunning} />
            </div>
            <div class="flex gap-1.5">
              <button class="btn btn-success btn-xs" on:click={saveRelation} disabled={$taskRunning}>{$t('config.rel.save')}</button>
              <button class="btn btn-ghost btn-xs" on:click={closeRelForm}>{$t('common.cancel')}</button>
            </div>
          </div>
        {/if}

        <div class="flex gap-1.5 flex-wrap items-center">
          <button class="btn btn-primary btn-xs" on:click={() => openRelForm(null)} disabled={$taskRunning || entityOptions.length < 2}>{$t('config.rel.create')}</button>
          {#if entityOptions.length < 2}
            <span class="text-xs text-base-content/35 self-center">{$t('config.rel.needTwo')}</span>
          {/if}
          {#if rels.length > 0}
            {#if batchMode.relations}
              <button class="btn btn-ghost btn-xs" on:click={() => toggleSelectAll('relations', rels)}>全选</button>
              <button class="btn btn-error btn-xs" disabled={selectedIds.relations.length === 0} on:click={() => batchDeleteSettings('relations', 'relations')}>🗑 删除 ({selectedIds.relations.length})</button>
            {/if}
            <button class="btn btn-ghost btn-xs" on:click={() => toggleBatchMode('relations')}>{batchMode.relations ? '取消批量' : '☑️ 批量删除'}</button>
          {/if}
        </div>
      {/if}
    </div>
  </div>
</div>
