<script>
  import { onMount } from 'svelte';
  import { api, apiUpload } from '../lib/api.js';
  import { addToast, showConfirm, taskRunning, settings, config, progress } from '../lib/stores.js';

  export let sendToChat = async () => {};

  let docs = [];
  let loading = false;
  let uploading = false;
  let applying = false;
  let savingEdit = false;

  let selectedName = '';
  let docText = '';
  let docExtractable = false;
  let docPinned = false;
  let editing = false;
  let editBuffer = '';

  let fileInput;
  let showNewModal = false;
  let newDocName = '';
  let newDocText = '';

  onMount(loadDocs);

  async function loadDocs() {
    loading = true;
    try {
      docs = (await api('GET', '/api/docs')) || [];
    } catch (e) {
      addToast(e.message, 'error');
    } finally {
      loading = false;
    }
  }

  async function selectDoc(name) {
    selectedName = name;
    editing = false;
    try {
      const res = await api('GET', '/api/docs/' + encodeURIComponent(name));
      docText = res.text || '';
      docExtractable = !!res.extractable;
      docPinned = !!res.pinned;
    } catch (e) {
      addToast(e.message, 'error');
    }
  }

  async function handleUpload(e) {
    const files = e.currentTarget.files;
    if (!files || files.length === 0) return;
    uploading = true;
    try {
      const fd = new FormData();
      for (const f of Array.from(files)) {
        fd.append('file', f);
      }
      const res = await apiUpload('/api/docs', fd);
      docs = res.docs || [];
      addToast(`已上传 ${(res.saved || []).length} 份文档`, 'success');
      if (res.saved?.length > 0) {
        await selectDoc(res.saved[0].name);
      }
    } catch (err) {
      addToast(err.message || '上传失败', 'error');
    } finally {
      uploading = false;
      if (fileInput) fileInput.value = '';
    }
  }

  async function createNewDoc() {
    let name = newDocName.trim();
    if (!name) { addToast('请填写文件名（如：战力红线.md）', 'error'); return; }
    if (!name.includes('.')) name += '.md';
    if (!newDocText.trim()) { addToast('请填写文档内容', 'error'); return; }
    uploading = true;
    try {
      const blob = new Blob([newDocText], { type: 'text/markdown;charset=utf-8' });
      const fd = new FormData();
      fd.append('file', blob, name);
      const res = await apiUpload('/api/docs', fd);
      docs = res.docs || [];
      showNewModal = false;
      newDocName = '';
      newDocText = '';
      addToast(`已保存文档「${name}」`, 'success');
      await selectDoc(name);
    } catch (err) {
      addToast(err.message || '创建失败', 'error');
    } finally {
      uploading = false;
    }
  }

  async function togglePin(item) {
    try {
      const res = await api('PUT', '/api/docs/' + encodeURIComponent(item.name), { pinned: !item.pinned });
      docs = res.docs || [];
      if (selectedName === item.name) docPinned = !item.pinned;
      addToast(!item.pinned ? `已将「${item.name}」设为权威参考（FactCheck 自动核查）` : `已取消「${item.name}」权威参考`, 'info');
    } catch (e) { addToast(e.message, 'error'); }
  }

  function startEdit() {
    editBuffer = docText;
    editing = true;
  }

  async function saveEdit() {
    if (!selectedName) return;
    savingEdit = true;
    try {
      const res = await api('PUT', '/api/docs/' + encodeURIComponent(selectedName), { text: editBuffer });
      docs = res.docs || [];
      docText = editBuffer;
      editing = false;
      addToast('文档内容已保存', 'success');
    } catch (e) { addToast(e.message, 'error'); }
    finally { savingEdit = false; }
  }

  async function removeDoc(name) {
    showConfirm(`确定删除文档「${name}」吗？`, async () => {
      try {
        const res = await api('DELETE', '/api/docs/' + encodeURIComponent(name));
        docs = res.docs || [];
        if (selectedName === name) {
          selectedName = '';
          docText = '';
        }
        addToast('已删除', 'success');
      } catch (e) { addToast(e.message, 'error'); }
    });
  }

  async function applyDoc(action) {
    if (!selectedName) return;
    applying = true;
    try {
      const res = await api('POST', '/api/docs/' + encodeURIComponent(selectedName) + '/apply', { action });
      if (action === 'settings_all' || action === 'settings_rules') {
        if (res.settings) settings.set(res.settings);
        if (res.config) config.set(res.config);
        const r = res.result || {};
        if (action === 'settings_rules') {
          addToast(`已从「${selectedName}」提炼 ${r.added_rules || 0} 条核心规则/禁令`, 'success');
        } else {
          addToast(`已导入：规则 ${r.added_rules || 0} 条、角色 ${r.added_characters || 0} 个、世界观 ${r.added_worldview || 0} 条`, 'success');
        }
      } else {
        if (res.progress) progress.set(res.progress);
        const arcsN = res.parsed_arcs || 0;
        const chsN = res.parsed_chapters ?? res.parsed_count ?? 0;
        if (arcsN > 0 && chsN > 0) {
          addToast(`已从「${selectedName}」解析 ${arcsN} 卷、${chsN} 章大纲`, 'success');
        } else if (arcsN > 0) {
          addToast(`已从「${selectedName}」解析 ${arcsN} 卷骨架`, 'success');
        } else {
          addToast(`已从「${selectedName}」解析 ${chsN} 章大纲`, 'success');
        }
      }
    } catch (e) {
      addToast(e.message || '解析失败', 'error');
    } finally {
      applying = false;
    }
  }

  async function sendDocToChat() {
    if (!selectedName || !docText) return;
    const text = docText.length > 50000 ? docText.slice(0, 50000) + '\n[...已截断...]' : docText;
    await sendToChat(`请参考文档库中的权威文档【${selectedName}】：\n\`\`\`\n${text}\n\`\`\``);
  }

  function formatSize(bytes) {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
    return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
  }
</script>

<input
  bind:this={fileInput}
  type="file"
  class="hidden"
  multiple
  accept=".txt,.md,.markdown,.json,.csv,.yaml,.yml,.xml,.html,.log,.docx"
  on:change={handleUpload}
/>

<div class="space-y-3">
  <div class="flex items-center justify-between flex-wrap gap-2 px-1">
    <div>
      <h2 class="text-base font-semibold">📁 权威文档与世界观存储库</h2>
      <p class="text-xs text-base-content/55">集中存放你的世界观圣经、战力设定、大纲原稿；勾选 📌「权威参考」后每章 FactCheck 会自动对照核查，也可一键解析进设定或大纲。</p>
    </div>
    <div class="flex gap-1.5">
      <button class="btn btn-secondary btn-xs" on:click={() => showNewModal = !showNewModal} disabled={uploading}>
        + 新建文本文档
      </button>
      <button class="btn btn-primary btn-xs" on:click={() => fileInput?.click()} disabled={uploading}>
        {#if uploading}
          <span class="loading loading-spinner loading-xs"></span>上传中...
        {:else}
          📤 上传文档（支持多选）
        {/if}
      </button>
    </div>
  </div>

  {#if showNewModal}
    <div class="card bg-base-200 border border-primary/30 shadow-sm">
      <div class="card-body p-4 gap-2">
        <h3 class="text-sm font-semibold">新建权威文档</h3>
        <input type="text" class="input input-sm input-bordered w-full" bind:value={newDocName} placeholder="文件名，如：世界观圣经.md" />
        <textarea class="textarea textarea-sm textarea-bordered w-full h-36 text-sm" bind:value={newDocText} placeholder="粘贴或输入你的世界观、战力规则、术语表等内容..."></textarea>
        <div class="flex justify-end gap-1.5">
          <button class="btn btn-ghost btn-xs" on:click={() => showNewModal = false}>取消</button>
          <button class="btn btn-success btn-xs" on:click={createNewDoc} disabled={uploading}>保存</button>
        </div>
      </div>
    </div>
  {/if}

  <div class="grid grid-cols-[240px_1fr] gap-3" style="min-height:460px">
    <!-- 左侧文档列表 -->
    <div class="card bg-base-200 shadow-sm overflow-y-auto max-h-[calc(100vh-220px)]">
      <div class="p-2 border-b border-base-content/10 text-xs text-base-content/50 flex justify-between">
        <span>文档列表 ({docs.length})</span>
        <span>📌 = 自动核查参考</span>
      </div>
      {#if loading}
        <div class="p-4 text-center text-xs text-base-content/40">加载中...</div>
      {:else if docs.length === 0}
        <div class="p-4 text-center text-xs text-base-content/40 space-y-2">
          <p>暂无文档</p>
          <p>点击右上角上传你的 `.md` / `.txt` / `.docx` 权威文档</p>
        </div>
      {:else}
        <ul class="menu menu-sm p-1 w-full gap-0.5">
          {#each docs as d (d.name)}
            <li>
              <button
                class="flex items-center gap-1.5 w-full text-left {selectedName === d.name ? 'active' : ''}"
                on:click={() => selectDoc(d.name)}
              >
                <span class="shrink-0">{d.pinned ? '📌' : '📄'}</span>
                <span class="flex-1 truncate text-xs font-medium">{d.name}</span>
                <span class="text-[10px] opacity-50 shrink-0">{formatSize(d.size)}</span>
              </button>
            </li>
          {/each}
        </ul>
      {/if}
    </div>

    <!-- 右侧预览与操作 -->
    <div class="min-w-0">
      {#if !selectedName}
        <div class="card bg-base-200 shadow-sm h-full flex items-center justify-center p-10 text-center text-base-content/45">
          <div class="text-4xl mb-2">📚</div>
          <p class="text-sm">在左侧选择一份文档查看内容，或上传新文档。</p>
        </div>
      {:else}
        <div class="card bg-base-200 shadow-sm">
          <div class="card-body p-4 gap-2.5">
            <div class="flex items-center justify-between flex-wrap gap-2">
              <div class="flex items-center gap-2 min-w-0">
                <h3 class="text-base font-semibold truncate">{selectedName}</h3>
                {#if docPinned}
                  <span class="badge badge-xs badge-primary">📌 权威参考</span>
                {/if}
              </div>
              <div class="flex flex-wrap gap-1.5">
                <button
                  class="btn btn-xs {docPinned ? 'btn-primary' : 'btn-outline'}"
                  on:click={() => togglePin({ name: selectedName, pinned: docPinned })}
                  disabled={!docExtractable}
                  title="设为权威参考后，每章 FactCheck 核查会自动对照本文件（最多注入 12KB）"
                >
                  {docPinned ? '📌 已设为权威参考' : '📌 设为权威参考'}
                </button>
                {#if docExtractable && selectedName.toLowerCase().endsWith('.md') || selectedName.toLowerCase().endsWith('.txt')}
                  {#if !editing}
                    <button class="btn btn-ghost btn-xs" on:click={startEdit}>✏️ 编辑</button>
                  {/if}
                {/if}
                <button class="btn btn-ghost btn-xs text-error" on:click={() => removeDoc(selectedName)}>🗑 删除</button>
              </div>
            </div>

            {#if docExtractable}
              <div class="flex flex-wrap gap-1.5 bg-base-300/60 rounded-lg p-2">
                <span class="text-xs text-base-content/50 self-center mr-1">快捷应用：</span>
                <button class="btn btn-secondary btn-xs" on:click={() => applyDoc('settings_rules')} disabled={$taskRunning || applying}>
                  🛡️ 提炼核心规则
                </button>
                <button class="btn btn-accent btn-xs" on:click={() => applyDoc('settings_all')} disabled={$taskRunning || applying}>
                  📚 解析导入设定
                </button>
                <button class="btn btn-outline btn-xs" on:click={() => applyDoc('outline_replace')} disabled={$taskRunning || applying}>
                  📝 解析为大纲
                </button>
                <button class="btn btn-outline btn-xs" on:click={() => applyDoc('outline_append')} disabled={$taskRunning || applying}>
                  ➕ 追加到大纲
                </button>
                <button class="btn btn-ghost btn-xs" on:click={sendDocToChat} disabled={$taskRunning || applying}>
                  💬 发给右侧助理
                </button>
              </div>
            {/if}

            {#if !docExtractable}
              <div class="alert alert-info text-xs py-2">该文件为二进制格式，已安全存档，暂不支持文本预览与直接注入。</div>
            {:else if editing}
              <textarea class="textarea textarea-bordered w-full h-[400px] text-sm font-mono leading-relaxed" bind:value={editBuffer}></textarea>
              <div class="flex justify-end gap-1.5">
                <button class="btn btn-ghost btn-xs" on:click={() => editing = false}>取消</button>
                <button class="btn btn-success btn-xs" on:click={saveEdit} disabled={savingEdit}>保存修改</button>
              </div>
            {:else}
              <pre class="bg-base-300 rounded-lg p-3 text-xs font-mono whitespace-pre-wrap break-words max-h-[440px] overflow-y-auto leading-relaxed">{docText}</pre>
            {/if}
          </div>
        </div>
      {/if}
    </div>
  </div>
</div>
