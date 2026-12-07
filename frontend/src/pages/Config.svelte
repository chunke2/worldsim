<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { apiConfig, config, progress, addToast, showConfirm, taskRunning, apiTestResult } from '../lib/stores.js';
  import { navigate } from '../lib/router.js';
  import { t } from '../lib/i18n/index.js';
  import { resolveChatCompletionsURL } from '../lib/apiUrl.js';
  import ConfigChangePanel from '../components/ConfigChangePanel.svelte';

  export const sendToChat = async () => {};

  $: cfgBase = $apiConfig?.base_url || '';
  $: cfgModel = $apiConfig?.model || '';
  $: cfgKey = $apiConfig?.has_api_key ? '••••••••' : '';
  $: cfgTimeout = $apiConfig?.http_timeout_seconds || 300;

  let localApiCfg = { base_url: '', url_strict: false, model: '', api_key: '', http_timeout_seconds: 300, max_tokens: 16384, context_budget_tokens: 128000 };
  let localNovelCfg = { base_url: '', url_strict: true, model: '', api_key: '', max_tokens: 8192, http_timeout_seconds: 300, context_budget_tokens: 22000, temperature: 0.9 };
  let novelEnabled = false;
  let localStoryCfg = { type: '', title: '', chapter_count: 30, target_words_per_chapter: 2500, writing_style: '', writing_pov: '', story_synopsis: '' };
  let testingApi = false;
  let testingNovel = false;
  let novelTestResult = null;

  const API_PROVIDER_PRESETS = [
    {
      id: 'deepseek',
      label: 'DeepSeek 官方 (api.deepseek.com)',
      base_url: 'https://api.deepseek.com',
      url_strict: false,
      timeout: 300,
      hint: '支持自动前缀缓存（命中约 1 折），欧洲 11:00 后为低谷半价时段。',
      models: [
        { id: 'deepseek-flash', label: 'deepseek-flash（推荐主力：高速且支持思考切换）', max_tokens: 16384, budget: 128000 },
        { id: 'deepseek-v4-pro', label: 'deepseek-v4-pro（旗舰推理：大纲/精修）', max_tokens: 32000, budget: 128000 },
        { id: 'deepseek-chat', label: 'deepseek-chat（兼容旧版别名）', max_tokens: 8192, budget: 64000 },
        { id: 'deepseek-reasoner', label: 'deepseek-reasoner（兼容旧版推理别名）', max_tokens: 32000, budget: 64000 },
      ],
    },
    {
      id: 'gemini',
      label: 'Google Gemini 官方 (OpenAI 兼容接口)',
      base_url: 'https://generativelanguage.googleapis.com/v1beta/openai',
      url_strict: true,
      timeout: 300,
      hint: '已自动开启严格 URL 模式；欧洲可直连（国内需在 api.json 配 proxy_url）。',
      models: [
        { id: 'gemini-3.5-flash-lite', label: 'gemini-3.5-flash-lite（轻量高频，免费层 500 RPD）', max_tokens: 16384, budget: 900000 },
        { id: 'gemini-4-hydrogen', label: 'gemini-4-hydrogen（通用主力，1M 上下文）', max_tokens: 32768, budget: 900000 },
        { id: 'gemini-3.8-flash', label: 'gemini-3.8-flash（快速均衡）', max_tokens: 32768, budget: 900000 },
        { id: 'gemini-3.1-pro-preview', label: 'gemini-3.1-pro-preview（旗舰推理，需付费层）', max_tokens: 32768, budget: 900000 },
        { id: 'gemini-4-neon', label: 'gemini-4-neon（旗舰新模型，需付费层）', max_tokens: 32768, budget: 900000 },
      ],
    },
    {
      id: 'openai',
      label: 'OpenAI 官方 (api.openai.com/v1)',
      base_url: 'https://api.openai.com/v1',
      url_strict: false,
      timeout: 300,
      hint: '标准 OpenAI 官方接口。',
      models: [
        { id: 'gpt-4o', label: 'gpt-4o（通用均衡）', max_tokens: 16384, budget: 128000 },
        { id: 'gpt-4o-mini', label: 'gpt-4o-mini（轻量快速）', max_tokens: 16384, budget: 128000 },
      ],
    },
    {
      id: 'openrouter',
      label: 'OpenRouter 聚合中转 (openrouter.ai)',
      base_url: 'https://openrouter.ai/api/v1',
      url_strict: false,
      timeout: 300,
      hint: '可在一个 Key 下调用多厂模型，模型名需带厂商前缀。',
      models: [
        { id: 'deepseek/deepseek-chat', label: 'deepseek/deepseek-chat', max_tokens: 16384, budget: 128000 },
        { id: 'google/gemini-2.5-flash', label: 'google/gemini-2.5-flash', max_tokens: 32768, budget: 900000 },
        { id: 'anthropic/claude-sonnet-4', label: 'anthropic/claude-sonnet-4', max_tokens: 16384, budget: 200000 },
      ],
    },
  ];

  $: matchedPreset = API_PROVIDER_PRESETS.find(
    p => (localApiCfg.base_url || '').trim().replace(/\/+$/, '') === p.base_url
  ) || null;
  $: selectedPresetId = matchedPreset ? matchedPreset.id : 'custom';
  $: presetModels = matchedPreset ? matchedPreset.models : [];
  $: matchedModelMeta = presetModels.find(m => m.id === (localApiCfg.model || '').trim()) || null;
  $: recommendedMaxTokens = matchedModelMeta ? matchedModelMeta.max_tokens : 16384;
  $: recommendedBudget = matchedModelMeta ? matchedModelMeta.budget : 128000;

  function applyProviderPreset(presetId) {
    const preset = API_PROVIDER_PRESETS.find(p => p.id === presetId);
    if (!preset) return;
    const firstModel = preset.models[0];
    localApiCfg = {
      ...localApiCfg,
      base_url: preset.base_url,
      url_strict: preset.url_strict,
      http_timeout_seconds: preset.timeout,
      model: firstModel ? firstModel.id : localApiCfg.model,
      max_tokens: firstModel ? firstModel.max_tokens : 16384,
      context_budget_tokens: firstModel ? firstModel.budget : 128000,
    };
  }

  function applyPresetModel(modelId) {
    const meta = presetModels.find(m => m.id === modelId);
    if (!meta) {
      localApiCfg = { ...localApiCfg, model: modelId };
      return;
    }
    localApiCfg = {
      ...localApiCfg,
      model: meta.id,
      max_tokens: meta.max_tokens,
      context_budget_tokens: meta.budget,
    };
  }

  $: resolvedChatURL = resolveChatCompletionsURL(localApiCfg.base_url, !!localApiCfg.url_strict);

  let apiCfgSnapshot = '';
  let storyCfgSnapshot = '';

  $: if ($apiConfig) {
    const snap = JSON.stringify($apiConfig);
    if (snap !== apiCfgSnapshot) {
      localApiCfg = {
        base_url: '', url_strict: false, model: '', api_key: '', http_timeout_seconds: 300, max_tokens: 0, context_budget_tokens: 900000,
        ...$apiConfig,
        api_key: '',
        url_strict: !!$apiConfig.url_strict,
      };
      const nc = $apiConfig.novel || {};
      novelEnabled = Boolean(nc.base_url || nc.model);
      localNovelCfg = {
        base_url: nc.base_url || '',
        url_strict: nc.url_strict !== undefined ? !!nc.url_strict : true,
        model: nc.model || '',
        api_key: '',
        max_tokens: nc.max_tokens || 8192,
        http_timeout_seconds: nc.http_timeout_seconds || 300,
        context_budget_tokens: nc.context_budget_tokens || 22000,
        temperature: nc.temperature !== undefined && nc.temperature !== null ? nc.temperature : 0.9,
      };
      apiCfgSnapshot = snap;
    }
  }
  $: if ($config?.story) {
    const snap = JSON.stringify($config.story);
    if (snap !== storyCfgSnapshot) {
      localStoryCfg = { ...$config.story };
      storyCfgSnapshot = snap;
    }
  }

  $: hasAccepted = $progress?.chapters?.some(c => c.status === 'accepted') || false;
  $: savedNovelActive = Boolean($apiConfig?.novel?.base_url || $apiConfig?.novel?.model);
  $: resolvedNovelChatURL = resolveChatCompletionsURL(localNovelCfg.base_url, !!localNovelCfg.url_strict);

  function buildPrimaryPayload() {
    return {
      revision: $apiConfig?.revision,
      base_url: (localApiCfg.base_url || '').trim(),
      url_strict: !!localApiCfg.url_strict,
      model: (localApiCfg.model || '').trim(),
      api_key: localApiCfg.api_key || '',
      http_timeout_seconds: Number(localApiCfg.http_timeout_seconds) || 300,
      max_tokens: Number(localApiCfg.max_tokens) || 16384,
      context_budget_tokens: Number(localApiCfg.context_budget_tokens) || 128000,
    };
  }

  function buildNovelPayload() {
    const tempNum = Number(localNovelCfg.temperature);
    return {
      base_url: (localNovelCfg.base_url || '').trim(),
      url_strict: !!localNovelCfg.url_strict,
      model: (localNovelCfg.model || '').trim(),
      api_key: localNovelCfg.api_key || '',
      max_tokens: Number(localNovelCfg.max_tokens) || 8192,
      http_timeout_seconds: Number(localNovelCfg.http_timeout_seconds) || 300,
      context_budget_tokens: Number(localNovelCfg.context_budget_tokens) || 22000,
      temperature: Number.isFinite(tempNum) ? tempNum : 0.9,
    };
  }

  function applyLocalVllmNovelPreset() {
    localNovelCfg = {
      ...localNovelCfg,
      base_url: 'http://127.0.0.1:18000/v1',
      url_strict: true,
      model: 'eva-qwen2.5-32b',
      max_tokens: 8192,
      context_budget_tokens: 22000,
      http_timeout_seconds: 300,
      temperature: 0.9,
      api_key: $apiConfig?.novel?.has_api_key ? localNovelCfg.api_key : (localNovelCfg.api_key || 'sk-local'),
    };
  }

  onMount(async () => {
    try { apiConfig.set(await api('GET', '/api/config/api')); } catch (e) {}
    try { config.set(await api('GET', '/api/config')); } catch (e) {}
  });

  async function saveAPIConfig() {
    try {
      const saved = await api('PUT', '/api/config/api', buildPrimaryPayload());
      localApiCfg.api_key = '';
      apiConfig.set(saved);
      addToast($t('config.api.saved'), 'success');
    } catch (e) { addToast(e.message, 'error'); }
  }

  // 影响连接测试的字段签名；配置改动后据此自动清除持久化的测试结果
  const apiTestSig = c => JSON.stringify([c.base_url, !!c.url_strict, c.model, c.api_key, c.http_timeout_seconds, c.max_tokens]);
  $: if ($apiTestResult && apiTestSig(localApiCfg) !== $apiTestResult.sig) apiTestResult.set(null);

  const novelTestSig = c => JSON.stringify([c.base_url, !!c.url_strict, c.model, c.api_key, c.http_timeout_seconds, c.max_tokens, c.temperature]);
  $: if (novelTestResult && novelTestSig(localNovelCfg) !== novelTestResult.sig) novelTestResult = null;

  async function testAPIConfig() {
    testingApi = true;
    const payload = buildPrimaryPayload();
    const sig = apiTestSig(localApiCfg);
    try {
      const res = await api('POST', '/api/config/api/test', payload);
      apiTestResult.set({ ok: true, model: res.model, sig });
      addToast($t('config.api.testOk', { model: res.model }), 'success');
    } catch (e) {
      apiTestResult.set({ ok: false, error: e.message, sig });
      addToast(e.message, 'error');
    } finally {
      testingApi = false;
    }
  }

  async function saveNovelConfig() {
    try {
      const body = novelEnabled
        ? { revision: $apiConfig?.revision, novel: buildNovelPayload() }
        : { revision: $apiConfig?.revision, novel: null };
      const saved = await api('PUT', '/api/config/api', body);
      localNovelCfg.api_key = '';
      apiConfig.set(saved);
      addToast(novelEnabled ? '正文写作专用接口已保存' : '已关闭正文独立分流，恢复跟随大脑层', 'success');
    } catch (e) { addToast(e.message, 'error'); }
  }

  async function testNovelConfig() {
    testingNovel = true;
    const sig = novelTestSig(localNovelCfg);
    try {
      const res = await api('POST', '/api/config/api/test?target=novel', { novel: buildNovelPayload() });
      novelTestResult = { ok: true, model: res.model, sig };
      addToast($t('config.api.testOk', { model: res.model }), 'success');
    } catch (e) {
      novelTestResult = { ok: false, error: e.message, sig };
      addToast(e.message, 'error');
    } finally {
      testingNovel = false;
    }
  }

  // 直接保存故事配置（不经过 AI），存在已确认章节且关键设定有变化时提示协调
  async function saveStoryConfig() {
    const prev = $config?.story || {};
    const story = {
      ...localStoryCfg,
      chapter_count: Number(localStoryCfg.chapter_count) || 30,
      target_words_per_chapter: Number(localStoryCfg.target_words_per_chapter) || 2500,
    };
    const settingsChanged =
      story.type !== prev.type ||
      story.writing_style !== prev.writing_style ||
      story.writing_pov !== prev.writing_pov ||
      story.story_synopsis !== prev.story_synopsis;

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

</script>

<div class="space-y-3">
  <ConfigChangePanel />
  <!-- Dual-Brain API Config: Brain Layer + Prose Layer side by side -->
  <div class="grid grid-cols-1 lg:grid-cols-2 gap-3">
    <div class="card bg-base-200 shadow-sm">
      <div class="card-body p-4 gap-2">
        <div class="flex items-center justify-between gap-2">
          <h3 class="card-title text-base">{$t('config.api.title')} · 大脑层</h3>
          <span class="badge badge-sm badge-primary badge-outline">对话助理 / 大纲 / 核查</span>
        </div>
        <p class="text-xs text-base-content/55 -mt-1">负责：对话助理工具调度、大纲生成与修改、事实核查、章节摘要、记忆更新。</p>
        <div class="grid grid-cols-2 gap-x-3 gap-y-1.5">
          <div class="col-span-2">
            <span class="text-xs text-base-content/50 mb-0.5 block">服务商模板（选定后自动填充 URL、Model 与推荐 Tokens）</span>
            <select
              class="select select-sm select-bordered w-full"
              value={selectedPresetId}
              on:change={(e) => applyProviderPreset(e.currentTarget.value)}
              disabled={$taskRunning || testingApi}
            >
              {#each API_PROVIDER_PRESETS as p}
                <option value={p.id}>{p.label}</option>
              {/each}
              <option value="custom">自定义 URL / 其他中转站</option>
            </select>
            {#if matchedPreset?.hint}
              <p class="text-xs text-primary/80 mt-1">{matchedPreset.hint}</p>
            {/if}
          </div>
          <div class="col-span-2">
            <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.api.baseUrl')}</span>
            <input type="text" class="input input-sm w-full" bind:value={localApiCfg.base_url} placeholder="https://api.deepseek.com" disabled={$taskRunning || testingApi} />
            <label class="label cursor-pointer justify-start gap-2 py-1 px-0 min-h-0">
              <input type="checkbox" class="toggle toggle-xs" bind:checked={localApiCfg.url_strict} disabled={$taskRunning || testingApi} />
              <span class="label-text text-xs text-base-content/60">{$t('config.api.urlStrict')}</span>
            </label>
            <p class="text-xs text-base-content/45 mb-1">{$t('config.api.urlStrictHint')}</p>
            {#if resolvedChatURL}
              <p class="text-xs text-base-content/50 break-all">
                {$t('config.api.resolvedUrl')}: <code class="font-mono text-primary/80">{resolvedChatURL}</code>
              </p>
            {/if}
          </div>
          <div class="col-span-2">
            <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.api.model')}（可从预设选择，也可手动修改）</span>
            {#if presetModels.length > 0}
              <select
                class="select select-sm select-bordered w-full mb-1.5"
                value={matchedModelMeta ? matchedModelMeta.id : '__custom__'}
                on:change={(e) => {
                  const v = e.currentTarget.value;
                  if (v !== '__custom__') applyPresetModel(v);
                }}
                disabled={$taskRunning || testingApi}
              >
                {#each presetModels as m}
                  <option value={m.id}>{m.label}</option>
                {/each}
                <option value="__custom__">手动输入其他模型名...</option>
              </select>
            {/if}
            <input type="text" class="input input-sm w-full" bind:value={localApiCfg.model} placeholder="deepseek-flash" disabled={$taskRunning || testingApi} />
          </div>
          <div>
            <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.api.timeout')}</span>
            <input type="number" class="input input-sm w-full" bind:value={localApiCfg.http_timeout_seconds} disabled={$taskRunning || testingApi} />
          </div>
          <div>
            <div class="flex items-center justify-between mb-0.5">
              <span class="text-xs text-base-content/50">{$t('config.api.maxTokens')}</span>
              {#if Number(localApiCfg.max_tokens) !== recommendedMaxTokens}
                <button
                  type="button"
                  class="link link-primary text-xs"
                  on:click={() => { localApiCfg.max_tokens = recommendedMaxTokens; }}
                  disabled={$taskRunning || testingApi}
                >
                  设为推荐 {recommendedMaxTokens}
                </button>
              {/if}
            </div>
            <input type="number" class="input input-sm w-full" bind:value={localApiCfg.max_tokens} placeholder="16384" disabled={$taskRunning || testingApi} title={$t('config.api.maxTokens.tooltip')} />
            <p class="text-[11px] text-base-content/50 mt-0.5">
              推荐 {recommendedMaxTokens}（写长章节建议 ≥16384，推理模型建议 32000）
            </p>
          </div>
          <div class="col-span-2">
            <div class="flex items-center justify-between mb-0.5">
              <span class="text-xs text-base-content/50">{$t('config.api.budget')}</span>
              {#if Number(localApiCfg.context_budget_tokens) !== recommendedBudget}
                <button
                  type="button"
                  class="link link-primary text-xs"
                  on:click={() => { localApiCfg.context_budget_tokens = recommendedBudget; }}
                  disabled={$taskRunning || testingApi}
                >
                  设为推荐 {recommendedBudget}
                </button>
              {/if}
            </div>
            <input type="number" class="input input-sm w-full" bind:value={localApiCfg.context_budget_tokens} placeholder="128000" disabled={$taskRunning || testingApi} title={$t('config.api.budget.tooltip')} />
          </div>
          <div class="col-span-2">
            <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.api.key')}</span>
            <input type="password" class="input input-sm w-full" bind:value={localApiCfg.api_key} placeholder={$apiConfig?.has_api_key ? '已保存密钥；留空保留，输入新值替换' : 'sk-...'} disabled={$taskRunning || testingApi} />
          </div>
        </div>
        {#if $apiTestResult}
          <div class="text-xs rounded-md border px-2.5 py-1.5 {$apiTestResult.ok ? 'border-success/40 bg-success/10 text-success' : 'border-error/40 bg-error/10 text-error'}">
            {#if $apiTestResult.ok}
              ✓ {$t('config.api.testResultOk', { model: $apiTestResult.model })}
            {:else}
              ✕ {$t('config.api.testResultFail', { error: $apiTestResult.error })}
            {/if}
          </div>
        {/if}
        <div class="flex justify-end gap-2">
          <button class="btn btn-xs {$apiTestResult ? ($apiTestResult.ok ? 'btn-success btn-outline' : 'btn-error btn-outline') : 'btn-outline'}" on:click={testAPIConfig} disabled={$taskRunning || testingApi}>
            {#if testingApi}
              <span class="loading loading-spinner loading-xs"></span>{$t('config.api.testing')}
            {:else}
              {$t('config.api.test')}
            {/if}
          </button>
          <button class="btn btn-primary btn-xs" on:click={saveAPIConfig} disabled={$taskRunning || testingApi}>{$t('common.save')}</button>
        </div>
      </div>
    </div>

    <div class="card bg-base-200 shadow-sm">
      <div class="card-body p-4 gap-2">
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-2 flex-wrap">
            <h3 class="card-title text-base">正文写作专用接口 · 写作层</h3>
            <span class="badge badge-sm {savedNovelActive ? 'badge-success' : 'badge-ghost'}">
              {savedNovelActive ? '已启用独立分流' : '跟随大脑层'}
            </span>
          </div>
          <label class="label cursor-pointer gap-2 py-0 px-0 min-h-0">
            <span class="label-text text-xs">启用独立分流</span>
            <input type="checkbox" class="toggle toggle-xs toggle-success" bind:checked={novelEnabled} disabled={$taskRunning || testingNovel} />
          </label>
        </div>
        <p class="text-xs text-base-content/55 -mt-1">负责：章节正文写作、整章重写、局部润色、章节字数调整。</p>

        {#if novelEnabled}
          <div class="flex justify-end">
            <button
              type="button"
              class="btn btn-xs btn-ghost text-primary"
              on:click={applyLocalVllmNovelPreset}
              disabled={$taskRunning || testingNovel}
            >
              填入本地 / Vast.ai vLLM 模板
            </button>
          </div>
          <div class="grid grid-cols-2 gap-x-3 gap-y-1.5">
            <div class="col-span-2">
              <span class="text-xs text-base-content/50 mb-0.5 block">正文 Base URL</span>
              <input type="text" class="input input-sm w-full" bind:value={localNovelCfg.base_url} placeholder="http://127.0.0.1:18000/v1" disabled={$taskRunning || testingNovel} />
              <label class="label cursor-pointer justify-start gap-2 py-1 px-0 min-h-0">
                <input type="checkbox" class="toggle toggle-xs" bind:checked={localNovelCfg.url_strict} disabled={$taskRunning || testingNovel} />
                <span class="label-text text-xs text-base-content/60">{$t('config.api.urlStrict')}</span>
              </label>
              {#if resolvedNovelChatURL}
                <p class="text-xs text-base-content/50 break-all">
                  {$t('config.api.resolvedUrl')}: <code class="font-mono text-primary/80">{resolvedNovelChatURL}</code>
                </p>
              {/if}
            </div>
            <div class="col-span-2">
              <span class="text-xs text-base-content/50 mb-0.5 block">写作模型 (Model)</span>
              <input type="text" class="input input-sm w-full" bind:value={localNovelCfg.model} placeholder="eva-qwen2.5-32b" disabled={$taskRunning || testingNovel} />
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">最大输出 Tokens</span>
              <input type="number" class="input input-sm w-full" bind:value={localNovelCfg.max_tokens} placeholder="8192" disabled={$taskRunning || testingNovel} />
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">上下文预算 Tokens</span>
              <input type="number" class="input input-sm w-full" bind:value={localNovelCfg.context_budget_tokens} placeholder="22000" disabled={$taskRunning || testingNovel} />
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">温度 (Temperature)</span>
              <input type="number" step="0.05" min="0" max="2" class="input input-sm w-full" bind:value={localNovelCfg.temperature} placeholder="0.9" disabled={$taskRunning || testingNovel} />
            </div>
            <div>
              <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.api.timeout')}</span>
              <input type="number" class="input input-sm w-full" bind:value={localNovelCfg.http_timeout_seconds} placeholder="300" disabled={$taskRunning || testingNovel} />
            </div>
            <div class="col-span-2">
              <span class="text-xs text-base-content/50 mb-0.5 block">正文 API Key</span>
              <input type="password" class="input input-sm w-full" bind:value={localNovelCfg.api_key} placeholder={$apiConfig?.novel?.has_api_key ? '已保存密钥；留空保留，输入新值替换' : '本地 vLLM 可填 sk-local'} disabled={$taskRunning || testingNovel} />
            </div>
          </div>
          <p class="text-[11px] text-base-content/50">高级采样参数（如 min_p / repetition_penalty）保存在 api.json 中，保存本卡片时自动保留。</p>
          {#if novelTestResult}
            <div class="text-xs rounded-md border px-2.5 py-1.5 {novelTestResult.ok ? 'border-success/40 bg-success/10 text-success' : 'border-error/40 bg-error/10 text-error'}">
              {#if novelTestResult.ok}
                ✓ {$t('config.api.testResultOk', { model: novelTestResult.model })}
              {:else}
                ✕ {$t('config.api.testResultFail', { error: novelTestResult.error })}
              {/if}
            </div>
          {/if}
          <div class="flex justify-end gap-2 mt-auto">
            <button class="btn btn-xs {novelTestResult ? (novelTestResult.ok ? 'btn-success btn-outline' : 'btn-error btn-outline') : 'btn-outline'}" on:click={testNovelConfig} disabled={$taskRunning || testingNovel}>
              {#if testingNovel}
                <span class="loading loading-spinner loading-xs"></span>{$t('config.api.testing')}
              {:else}
                测试正文连接
              {/if}
            </button>
            <button class="btn btn-primary btn-xs" on:click={saveNovelConfig} disabled={$taskRunning || testingNovel}>保存写作层</button>
          </div>
        {:else}
          <div class="alert text-xs py-2.5 px-3 bg-base-300/60 border border-base-content/10">
            <span>未开启独立分流。章节正文将直接使用左侧大脑层主接口模型；打开右上角开关可为正文单独指定模型（如 Vast.ai 全精度 EVA-Qwen2.5-32B）。</span>
          </div>
          {#if savedNovelActive}
            <div class="flex justify-end mt-auto">
              <button class="btn btn-warning btn-xs" on:click={saveNovelConfig} disabled={$taskRunning || testingNovel}>保存（关闭正文分流）</button>
            </div>
          {/if}
        {/if}
      </div>
    </div>
  </div>

  <!-- Story Config -->
  <div class="card bg-base-200 shadow-sm">
    <div class="card-body p-4 gap-2">
      <h3 class="card-title text-base">{$t('config.story.title')}</h3>
      {#if hasAccepted}
        <div class="alert alert-warning text-xs py-1.5 px-3">
          <span>{$t('config.story.acceptedHint')}</span>
        </div>
      {/if}
      <div class="grid grid-cols-2 lg:grid-cols-4 gap-x-3 gap-y-1.5">
        <div>
          <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.story.type')}</span>
          <input type="text" class="input input-sm w-full" bind:value={localStoryCfg.type} placeholder={$t('config.story.type.placeholder')} disabled={$taskRunning} />
        </div>
        <div>
          <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.story.titleField')}</span>
          <input type="text" class="input input-sm w-full" bind:value={localStoryCfg.title} placeholder={$t('config.story.title.placeholder')} disabled={$taskRunning} />
        </div>
        <div>
          <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.story.chapterCount')}</span>
          <input type="number" class="input input-sm w-full" bind:value={localStoryCfg.chapter_count} disabled={$taskRunning} />
        </div>
        <div>
          <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.story.targetWords')}</span>
          <input type="number" class="input input-sm w-full" bind:value={localStoryCfg.target_words_per_chapter} disabled={$taskRunning} />
        </div>
      </div>
      <div class="flex justify-end">
        <button class="btn btn-primary btn-xs" on:click={saveStoryConfig} disabled={$taskRunning}>{$t('common.save')}</button>
      </div>
    </div>
  </div>

  <!-- Writing Style & POV -->
  <div class="card bg-base-200 shadow-sm">
    <div class="card-body p-4 gap-2">
      <h3 class="card-title text-base">{$t('config.style.title')}</h3>
      <div>
        <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.style.label')}</span>
        <textarea class="textarea w-full h-28 text-base" bind:value={localStoryCfg.writing_style} placeholder={$t('config.style.placeholder')} disabled={$taskRunning}></textarea>
      </div>
      <div>
        <span class="text-xs text-base-content/50 mb-0.5 block">{$t('config.pov.label')}</span>
        <textarea class="textarea w-full h-20 text-base" bind:value={localStoryCfg.writing_pov} placeholder={$t('config.pov.placeholder')} disabled={$taskRunning}></textarea>
      </div>
      <div class="flex justify-end">
        <button class="btn btn-primary btn-xs" on:click={saveStoryConfig} disabled={$taskRunning}>{$t('common.save')}</button>
      </div>
    </div>
  </div>

  <!-- 设定入口提示 -->
  <div class="card bg-base-200 shadow-sm">
    <div class="card-body p-4 flex-row items-center justify-between gap-2">
      <div>
        <h3 class="text-sm font-semibold">📚 故事梗概、核心规则与人物/世界观设定已独立拆分</h3>
        <p class="text-xs text-base-content/55">前往「设定」页管理故事梗概、AI 提炼的核心数值/硬禁令、角色、世界观、组织与关系。</p>
      </div>
      <button class="btn btn-primary btn-xs shrink-0" on:click={() => navigate('settings')}>前往「设定」页 →</button>
    </div>
  </div>
</div>
