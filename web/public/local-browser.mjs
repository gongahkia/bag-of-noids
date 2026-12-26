import { copyTextButton, element } from './text.mjs';
import { icon } from './icons.mjs';
import { localAppURL } from './local-url.mjs';
import { downloadBlob, previewContent } from './attachments.mjs';
import { agentActivityPanel } from './agent-activity.mjs';
import { presentFileEdit } from './edit-replay.mjs';

export function localBrowser({ inspect, onDismiss } = {}) {
  const root = element('aside', undefined, 'local-browser'); root.hidden = true; root.inert = true; root.setAttribute('aria-label', 'Files, terminals and apps');
  const divider = element('div', undefined, 'browser-resize');
  divider.tabIndex = 0;
  divider.setAttribute('role', 'separator');
  divider.setAttribute('aria-label', 'Resize chat and preview');
  divider.setAttribute('aria-orientation', 'vertical');
  divider.setAttribute('aria-controls', 'main');
  const minChatWidth = 30, maxChatWidth = 70, defaultChatWidth = 50;
  divider.setAttribute('aria-valuemin', String(minChatWidth));
  divider.setAttribute('aria-valuemax', String(maxChatWidth));
  divider.setAttribute('aria-valuenow', String(defaultChatWidth));
  divider.setAttribute('aria-valuetext', '50% chat, 50% preview');
  let chatWidth = defaultChatWidth, resize;

  function setChatWidth(value) {
    chatWidth = Math.min(maxChatWidth, Math.max(minChatWidth, value));
    document.body.style.setProperty('--browser-chat-width', chatWidth + 'vw');
    const percent = Math.round(chatWidth);
    divider.setAttribute('aria-valuenow', String(percent));
    divider.setAttribute('aria-valuetext', percent + '% chat, ' + (100 - percent) + '% preview');
  }
  function stopResize() {
    if (!resize) return;
    const { pointer } = resize;
    resize = undefined;
    if (divider.hasPointerCapture(pointer)) divider.releasePointerCapture(pointer);
    document.body.classList.remove('local-browser-resizing');
  }
  divider.addEventListener('pointerdown', event => {
    if (event.button !== 0 || resize) return;
    event.preventDefault();
    divider.focus({ preventScroll: true });
    resize = { pointer: event.pointerId, x: event.clientX, width: chatWidth };
    divider.setPointerCapture(event.pointerId);
    document.body.classList.add('local-browser-resizing');
  });
  divider.addEventListener('pointermove', event => {
    if (event.pointerId === resize?.pointer) setChatWidth(resize.width + (event.clientX - resize.x) * 100 / window.innerWidth);
  });
  for (const name of ['pointerup', 'pointercancel', 'lostpointercapture']) {
    divider.addEventListener(name, event => { if (event.pointerId === resize?.pointer) stopResize(); });
  }
  divider.addEventListener('keydown', event => {
    const step = event.shiftKey ? 10 : 2;
    const sizes = { ArrowLeft: chatWidth - step, ArrowRight: chatWidth + step, Home: minChatWidth, End: maxChatWidth, Enter: defaultChatWidth };
    if (!Object.hasOwn(sizes, event.key)) return;
    event.preventDefault();
    setChatWidth(sizes[event.key]);
  });
  divider.addEventListener('dblclick', () => setChatWidth(defaultChatWidth));
  window.addEventListener('blur', stopResize);
  const tabs = element('div', undefined, 'browser-tabs'); tabs.setAttribute('role', 'tablist'); tabs.setAttribute('aria-label', 'Files, terminals and apps');
  const announcement = element('span', '', 'sr-only'); announcement.setAttribute('role', 'status');
  const toolbar = element('div', undefined, 'browser-toolbar');
  const address = element('input'); address.type = 'url'; address.setAttribute('aria-label', 'Local app address'); address.readOnly = true;
  function tool(label, name, action) { const node = element('button', undefined, 'quiet icon-button'); node.type = 'button'; node.title = label; node.setAttribute('aria-label', label); node.append(icon(name)); node.addEventListener('click', action); return node; }
  const external = element('a', undefined, 'quiet icon-button'); external.target = '_blank'; external.rel = 'noopener noreferrer'; external.title = 'Open in browser'; external.setAttribute('aria-label', 'Open in browser'); external.append(icon('external-link'));
  const frames = element('div', undefined, 'browser-frames');
  const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)');
  const reload = tool('Reload local app', 'refresh-cw', () => { const tab = entries.find(item => item.id === selected); if (tab) void load(tab); });
  const selectedTab = () => entries.find(item => item.id === selected);
  const markdown = tool('Markdown preview', 'eye', () => selectedTab()?.toggleMarkdown?.());
  const copy = copyTextButton('Copy Markdown', () => selectedTab()?.markdownSource?.(), () => selectedTab()?.toggleMarkdown?.(false));
  const download = tool('Download file', 'download', () => {
    const tab = selectedTab();
    (tab?.download || tab?.downloadMarkdown)?.();
  });
  toolbar.append(reload, address, external, markdown, copy, download, tool('Close current tab', 'x', () => remove(selected))); root.append(divider, tabs, toolbar, frames, announcement);
  let entries = [], selected, counter = 0, origin, dragging, closing;
  function updateFileControls(entry) {
    if (entry.id !== selected) return;
    const rendered = Boolean(entry.markdownPreview && !entry.playingEdit);
    markdown.hidden = !entry.toggleMarkdown;
    markdown.disabled = Boolean(entry.playingEdit);
    copy.hidden = !entry.markdownSource;
    copy.disabled = markdown.disabled;
    markdown.setAttribute('aria-pressed', String(rendered));
    markdown.title = rendered ? 'Show raw Markdown' : 'Show Markdown preview';
    download.hidden = !(entry.download || entry.downloadMarkdown);
  }
  function select(id) {
    selected = id;
    for (const entry of entries) {
      const active = entry.id === id;
      if (entry.active !== active) {
        entry.active = active;
        if (active) entry.resume?.();
        else entry.suspend?.();
      }
      entry.button.setAttribute('aria-selected', String(active)); entry.button.tabIndex = active ? 0 : -1; entry.panel.hidden = !active;
      if (active) {
        const app = entry.kind === 'app'; address.value = app ? entry.url : entry.location || entry.title;
        address.type = app ? 'url' : 'text'; address.setAttribute('aria-label', app ? 'Local app address' : entry.kind === 'terminal' ? 'Terminal name' : 'File name');
        external.hidden = !app; if (app) external.href = entry.url; else external.removeAttribute('href');
        updateFileControls(entry);
        reload.hidden = entry.kind === 'terminal' || entry.kind === 'activity'; reload.title = app ? 'Reload local app' : 'Reload file'; reload.setAttribute('aria-label', reload.title);
      }
    }
  }
  function remove(id) {
    const index = entries.findIndex(entry => entry.id === id); if (index < 0) return;
    if (entries.length === 1) { close(true); return; }
    const [entry] = entries.splice(index, 1); entry.suspend?.(); entry.stopEdit?.(); entry.panel.remove();
    const restoreFocus = entry.row.contains(document.activeElement) || selected === id;
    entry.row.inert = true;
    if (selected === id) select(entries[Math.min(index, entries.length - 1)].id);
    if (restoreFocus) selectedTab()?.button.focus({ preventScroll: true });
    if (reducedMotion?.matches || !entry.row.animate) { entry.row.remove(); return; }
    const width = entry.row.getBoundingClientRect().width;
    const gap = getComputedStyle(tabs).columnGap;
    entry.row.classList.add('tab-closing');
    const exit = entry.row.animate(
      [{ width: width + 'px', marginInlineEnd: '0px', opacity: 1 },
        { width: '0px', marginInlineEnd: '-' + gap, opacity: 0, translate: '0 2px' }],
      { duration: 140, easing: 'cubic-bezier(.2, 0, 0, 1)', fill: 'forwards' });
    const removeRow = () => entry.row.remove();
    void exit.finished.then(removeRow, removeRow);
  }
  function close(restoreFocus = false) {
    if (!entries.length) return;
    stopResize();
    endDrag();
    const retired = closing = entries;
    for (const entry of retired) { entry.suspend?.(); entry.stopEdit?.(); }
    entries = []; root.inert = true; root.classList.remove('browser-expanded'); document.body.classList.remove('local-browser-open');
    if (restoreFocus) {
      const target = origin?.isConnected && !origin.closest('dialog:not([open]), [hidden], [inert]')
        ? origin : document.querySelector('#composer [role="textbox"], #message:not([hidden])');
      target?.focus({preventScroll:true});
      onDismiss?.();
    }
    origin = undefined;
    const transitions = root.getAnimations?.() || [];
    const finish = () => {
      if (closing !== retired) return;
      root.hidden = true;
      clearClosed();
    };
    if (!transitions.length) finish();
    else void Promise.allSettled(transitions.map(animation => animation.finished)).then(finish);
  }
  function clearClosed() {
    for (const entry of closing || []) { entry.row.remove(); entry.panel.remove(); }
    closing = undefined;
  }
  function closeFiles() { for (const entry of [...entries]) if (entry.kind === 'file') remove(entry.id); }
  function reorder(id, destination) {
    const index = entries.findIndex(entry => entry.id === id);
    if (index < 0) return;
    const next = Math.max(0, Math.min(entries.length - 1, destination));
    if (index === next) return;
    const [entry] = entries.splice(index, 1); entries.splice(next, 0, entry);
    // Move only tab labels. Moving an iframe's DOM node reloads its app.
    for (const item of entries) tabs.append(item.row);
    announcement.textContent = entry.title + ', tab ' + (next + 1) + ' of ' + entries.length;
  }
  function endDrag() { dragging = undefined; for (const entry of entries) entry.row.classList.remove('tab-dragging', 'tab-drop-before', 'tab-drop-after'); }
  function add(title, key, kind) {
    clearClosed();
    const id = 'preview-' + ++counter, row = element('div', undefined, 'browser-tab');
    const button = element('button', title, 'quiet'); button.type = 'button'; button.id = id + '-tab'; button.setAttribute('role', 'tab'); button.setAttribute('aria-controls', id); button.title = title; button.draggable = true;
    button.setAttribute('aria-keyshortcuts', 'Alt+Shift+ArrowLeft Alt+Shift+ArrowRight');
    const panel = element('section', undefined, 'browser-panel'); panel.id = id; panel.setAttribute('role', 'tabpanel'); panel.setAttribute('aria-labelledby', button.id);
    button.setAttribute('aria-selected', 'false'); button.tabIndex = -1; panel.hidden = true;
    button.addEventListener('click', () => select(id));
    button.addEventListener('keydown', event => {
      if (event.key === 'Delete') { event.preventDefault(); remove(id); return; }
      if (!['ArrowLeft','ArrowRight','Home','End'].includes(event.key)) return;
      event.preventDefault(); const at = entries.findIndex(item => item.id === id);
      if (event.altKey && event.shiftKey) { reorder(id, event.key === 'Home' ? 0 : event.key === 'End' ? entries.length - 1 : at + (event.key === 'ArrowLeft' ? -1 : 1)); button.focus({preventScroll:true}); button.scrollIntoView?.({block:'nearest',inline:'nearest'}); return; }
      const next = event.key === 'Home' ? 0 : event.key === 'End' ? entries.length - 1 : (at + (event.key === 'ArrowLeft' ? -1 : 1) + entries.length) % entries.length;
      select(entries[next].id); entries[next].button.focus();
    });
    button.addEventListener('dragstart', event => { dragging = id; row.classList.add('tab-dragging'); if (event.dataTransfer) { event.dataTransfer.effectAllowed = 'move'; event.dataTransfer.setData('text/plain', id); } });
    button.addEventListener('dragend', endDrag);
    row.addEventListener('dragover', event => {
      if (!dragging || dragging === id) return;
      event.preventDefault(); if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
      const before = event.clientX < row.getBoundingClientRect().left + row.getBoundingClientRect().width / 2;
      row.classList.toggle('tab-drop-before', before); row.classList.toggle('tab-drop-after', !before);
    });
    row.addEventListener('dragleave', () => row.classList.remove('tab-drop-before', 'tab-drop-after'));
    row.addEventListener('drop', event => {
      if (!dragging) return; event.preventDefault();
      if (dragging === id) { endDrag(); return; }
      const from = entries.findIndex(item => item.id === dragging), target = entries.findIndex(item => item.id === id);
      const after = event.clientX >= row.getBoundingClientRect().left + row.getBoundingClientRect().width / 2;
      reorder(dragging, target + Number(after) - Number(from < target)); endDrag();
    });
    row.append(button, tool('Close ' + title, 'x', () => remove(id))); tabs.append(row); frames.append(panel);
    if (!reducedMotion?.matches) {
      row.animate?.([{ opacity: 0, translate: '0 4px' }, { opacity: 1, translate: '0 0' }],
        { duration: 160, easing: 'cubic-bezier(.2, 0, 0, 1)' });
    }
    const entry = { id, title, key, kind, row, button, panel, page: 1 }; entries.push(entry); return entry;
  }
  function reveal(entry, trigger, focus = true) {
    origin = trigger;
    root.inert = false; root.hidden = false; root.classList.add('browser-expanded'); document.body.classList.add('local-browser-open'); select(entry.id);
    if (focus) entry.button.focus({preventScroll:true});
  }
  function notice(entry, message, loading = false) {
    const status = element('div', undefined, 'browser-notice'); status.setAttribute('role', loading ? 'status' : 'alert');
    status.append(icon(loading ? 'loader-circle' : 'globe'), element('p', message));
    if (!loading) {
      const link = element('a', 'Open in browser'); link.href = entry.url; link.target = '_blank'; link.rel = 'noopener noreferrer'; status.append(link);
    }
    entry.panel.replaceChildren(status);
  }
  function mount(entry) {
    const frame = element('iframe'); frame.title = 'Local app · ' + new URL(entry.url).host;
    frame.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-forms allow-downloads'); frame.referrerPolicy = 'no-referrer';
    frame.addEventListener('error', () => { if (entry.panel.contains(frame)) notice(entry, 'This app could not load in the preview. Try reloading, or open it in your browser.'); });
    frame.src = entry.url; entry.panel.replaceChildren(frame);
  }
  async function load(entry, focusSheet = false, readEdit) {
    const generation = entry.generation = (entry.generation || 0) + 1;
    if (entry.kind === 'file') {
      entry.stopEdit?.();
      entry.toggleMarkdown = undefined;
      entry.markdownSource = undefined;
      entry.downloadMarkdown = undefined;
      entry.pageCount = undefined;
      entry.sheets = undefined;
      updateFileControls(entry);
      const valid = () => entries.includes(entry) && entry.generation === generation;
      const clearHighlight = () => entry.row.classList.remove('file-edit-target', 'file-edit-active');
      clearHighlight();
      if (readEdit) entry.row.classList.add('file-edit-target');
      entry.panel.setAttribute('aria-busy', 'true');
      entry.panel.replaceChildren(element('p', 'Loading preview…', 'hint'));
      try {
        const change = readEdit && await readEdit(entry.page);
        const view = change?.result || await entry.load(entry.page);
        if (!valid()) return;
        entry.pageCount = view.kind === 'pdf' ? view.pages : undefined;
        entry.sheets = view.kind === 'table' ? view.sheets : undefined;
        const tools = element('div', undefined, 'preview-actions');
        if (view.kind === 'pdf') {
          entry.page = view.page;
          const previous = tool('Previous page', 'chevron-left', () => { entry.page--; void load(entry); });
          const next = tool('Next page', 'chevron-right', () => { entry.page++; void load(entry); });
          previous.disabled = entry.page <= 1; next.disabled = entry.page >= view.pages;
          tools.append(previous, element('span', 'Page ' + entry.page + ' of ' + view.pages, 'hint'), next);
        }
        if (view.kind === 'table' && view.sheets?.length) {
          entry.page = view.page;
          const select = element('select', undefined, 'workbook-sheet-picker');
          select.setAttribute('aria-label', 'Workbook sheet');
          view.sheets.forEach((name, index) => {
            const option = element('option', name);
            option.value = String(index + 1);
            select.append(option);
          });
          select.value = String(entry.page);
          select.addEventListener('change', () => {
            entry.page = Number(select.value);
            void load(entry, true);
          });
          tools.append(select);
          if (focusSheet) queueMicrotask(() => {
            if (entry.id === selected) select.focus({ preventScroll: true });
          });
        }
        const path = entry.location || entry.title;
        const markdownFile = !entry.prepare && view.kind === 'text' &&
          (['md', 'markdown'].includes(view.language) || /\.(md|markdown)$/i.test(path));
        const downloadable = !markdownFile || Boolean(entry.download || !view.truncated);
        const renderSource = source => previewContent(source, false, { downloadable, copy: !markdownFile });
        const original = entry.prepare ? entry.prepare(view) : renderSource(change?.original || view);
        entry.panel.replaceChildren(tools, original);
        entry.playingEdit = Boolean(change);
        let updateMarkdown;
        if (markdownFile) {
          entry.markdownPreview ??= true; // people want the page, not its symbols
          let rendered;
          updateMarkdown = () => {
            const show = Boolean(entry.markdownPreview && !entry.playingEdit);
            if (show && !rendered) {
              rendered = previewContent(view, false, { markdown: true, downloadable });
              original.after(rendered);
            }
            original.hidden = show;
            if (rendered) rendered.hidden = !show;
            updateFileControls(entry);
          };
          entry.markdownSource = () => original.querySelector('pre > code, pre.document-text');
          entry.toggleMarkdown = (show = !entry.markdownPreview) => {
            if (entry.playingEdit) return;
            entry.markdownPreview = show;
            updateMarkdown();
          };
          if (!view.truncated && !entry.download) {
            entry.downloadMarkdown = () => downloadBlob(new Blob([view.text], { type: 'text/markdown;charset=utf-8' }), path.split(/[\\/]/).at(-1));
          }
          updateMarkdown();
        }
        if (view.replay && entry.readReplay && !entry.prepare) {
          const play = element('button', 'Show edit', 'quiet'); play.type = 'button';
          tools.append(play);
          play.onclick = () => void load(entry, false, async page => {
            const edit = await entry.readReplay(view.replay, page);
            if (edit.before !== view.replay.before || edit.after !== view.replay.after) {
              throw new Error('The recorded revision changed. Reload this file.');
            }
            return { ...edit, result: { ...edit.result, replay: view.replay } };
          });
        }
        if (change) {
          const stop = presentFileEdit(original, change, {
            valid, renderSource, motion: window.matchMedia?.('(prefers-reduced-motion: reduce)'),
            started: () => {
              entry.row.classList.remove('file-edit-target');
              entry.row.classList.add('file-edit-active');
            },
            done: () => {
              clearHighlight();
              entry.playingEdit = false;
              updateMarkdown?.();
            },
            follow: node => {
              if (!entry.active) return;
              const panel = entry.panel.getBoundingClientRect(), target = node.getBoundingClientRect();
              if (target.top < panel.top || target.bottom > panel.bottom) {
                entry.panel.scrollTop += target.top - panel.top - 12;
              }
            },
          });
          entry.stopEdit = () => { stop(); clearHighlight(); entry.stopEdit = undefined; };
        }
        return view;
      } catch (error) {
        if (!valid()) return;
        clearHighlight();
        const message = element('p', error.message || 'The file could not be loaded. Reload to try again.', 'issue'); message.setAttribute('role', 'alert'); entry.panel.replaceChildren(message);
      } finally { if (entry.generation === generation) entry.panel.removeAttribute('aria-busy'); }
      return;
    }
    if (!inspect) { mount(entry); return; }
    notice(entry, 'Checking local app…', true);
    try {
      const result = await inspect(entry.url);
      if (!entries.includes(entry) || entry.generation !== generation) return;
      if (result.state === 'ready') mount(entry);
      else notice(entry, result.message || 'This app cannot be previewed. Open it in your browser to continue.');
    } catch (error) {
      if (entries.includes(entry) && entry.generation === generation) notice(entry, error.message || 'The app preview could not be checked. Try reloading.');
    }
  }
  function open(value, trigger) {
    const url = localAppURL(value); if (!url) return false;
    let entry = entries.find(item => item.kind === 'app' && item.url === url);
    if (!entry) {
      entry = add(new URL(url).host, url, 'app'); entry.url = url; void load(entry);
    }
    reveal(entry, trigger); return true;
  }
  function openFile({ key, name, location, load: read, download, prepare, readReplay, readEdit, context, trigger, focus = true, selectFile = true, automatic = false }) {
    if (!automatic) document.dispatchEvent(new window.Event('local-file-preview-open'));
    let entry = entries.find(item => item.kind === 'file' && item.key === key);
    if (!entry) entry = add(name, key, 'file');
    Object.assign(entry, { load: read, download, prepare, readReplay, context, location }); entry.panel.classList.add('browser-file');
    const loaded = load(entry, false, readEdit);
    if (selectFile) reveal(entry, trigger, focus);
    return loaded;
  }
  function openEdits({ context, operation, resources = operation.resources, request, trigger, automatic = false }) {
    const revealFirst = !automatic || root.inert || !root.contains(document.activeElement);
    for (const [index, change] of resources.entries()) {
      const read = async page => {
        const view = await request({ id: operation.id, path: change.path, source: operation.source, format: 'file', page });
        if ((view.before || '') !== (change.before || '') || (view.after || '') !== (change.after || '')) {
          throw new Error('The recorded revision changed. Select the file again.');
        }
        if (operation.scope === 'Staged code') {
          for (const file of [view.original, view.result]) file.note = [file.note, 'Staged code'].filter(Boolean).join(' · ');
        }
        return view;
      };
      const group = automatic ? operation.scope : operation.id;
      const name = /^(?:[a-z]:)?[\\/]/i.test(change.path) ? change.path.split(/[\\/]/).at(-1) : change.path;
      openFile({ context, name, location: change.path, key: JSON.stringify([context, operation.source || context, group, change.path]),
        trigger, selectFile: index === 0 && revealFirst, focus: !automatic, automatic,
        load: async page => (await read(page)).result, readEdit: read });
    }
  }
  function renderTerminal(entry, task, connected = true) {
    entry.task = task;
    const status = !connected ? 'Connection lost · Showing last received output' : task ? (task.engine || 'Agent') + ' · ' + (task.state || 'Waiting') : 'No longer in live activity · Showing last received output';
    entry.status.textContent = status;
    if (!task) return;
    entry.assignment.textContent = task.assignment || ''; entry.assignment.hidden = !task.assignment;
    entry.error.textContent = task.error || ''; entry.error.hidden = !task.error;
    const text = task.output || 'Waiting for agent output…';
    if (entry.log.textContent !== text) {
      const following = entry.panel.scrollHeight - entry.panel.scrollTop - entry.panel.clientHeight < 32;
      entry.log.textContent = text;
      if (following) entry.panel.scrollTop = entry.panel.scrollHeight;
    }
  }
  function terminalStart(task) { return task.started_at && !task.started_at.startsWith('0001-') ? task.started_at : ''; }
  function terminalKey(task, context) { return JSON.stringify([context, task.id, terminalStart(task)]); }
  function openTerminal(task, { context, trigger } = {}) {
    document.dispatchEvent(new window.Event('terminal-preview-open'));
    const key = terminalKey(task, context);
    let entry = entries.find(item => item.kind === 'terminal' && item.key === key);
    if (!entry) {
      entry = add((task.engine || task.title || 'Agent') + ' output', key, 'terminal'); entry.context = context; entry.taskID = task.id; entry.started = terminalStart(task);
      entry.panel.classList.add('browser-terminal');
      entry.status = element('p', '', 'hint'); entry.status.setAttribute('role', 'status');
      entry.assignment = element('p', '', 'hint'); entry.error = element('p', '', 'issue'); entry.log = element('pre', '', 'terminal-output');
      entry.panel.append(entry.status, entry.assignment, entry.error, entry.log);
    }
    renderTerminal(entry, task); reveal(entry, trigger);
    return entry;
  }
  function openActivity({ context, trigger, request }) {
    document.dispatchEvent(new window.Event('terminal-preview-open'));
    let entry = entries.find(item => item.kind === 'activity' && item.context === context);
    if (!entry) {
      entry = add('Agent activity', context, 'activity');
      entry.context = context;
      entry.panel.classList.add('browser-file', 'agent-activity');
      const activity = agentActivityPanel(entry.panel, {
        request,
        openCommand: (operation, origin) => openCommand(operation, { context, request, trigger: origin }),
        openFiles: (operation, resources, origin) => {
          openEdits({ context, operation, resources, request, trigger: origin });
          remove(entry.id);
        },
      });
      entry.resume = activity.activate;
      entry.suspend = activity.deactivate;
    }
    reveal(entry, trigger);
  }
  function openCommand(operation, { context, request, trigger }) {
    const task = { id: operation.id, engine: operation.command.argv?.[0], state: operation.state,
      assignment: operation.scope + ' · ' + operation.agent, output: 'Loading command output…' };
    const existing = entries.find(item => item.kind === 'terminal' && item.key === terminalKey(task, context));
    if (existing) { reveal(existing, trigger); return; }
    const entry = openTerminal(task, { context, trigger });
    entry.command = true;
    let token = 0, timer, pending = false;
    entry.suspend = () => { token++; pending = false; clearInterval(timer); };
    entry.resume = () => {
      const current = ++token;
      async function refresh() {
        if (pending) return;
        pending = true;
        try {
          const value = await request({ id: operation.id, source: operation.source });
          if (current !== token || !entry.active) return;
          const command = value.command;
          if (!command) return;
          const state = [value.state, command.exit_code === undefined ? '' : 'exit ' + command.exit_code,
            command.timed_out ? 'deadline exceeded' : '', command.truncated ? 'output truncated' : ''].filter(Boolean).join(' · ');
          renderTerminal(entry, { ...task, state, error: value.error, output: command.output ||
            (['proposed', 'executing'].includes(value.state) ? 'Waiting for command output…' : 'No command output.') });
          if (!['proposed', 'executing'].includes(value.state)) clearInterval(timer);
        } catch (error) {
          if (current === token) {
            entry.status.textContent = error.message || 'Command output is unavailable';
            clearInterval(timer);
          }
        } finally { if (current === token) pending = false; }
      }
      timer = setInterval(refresh, 650);
      void refresh();
    };
    entry.resume();
  }
  function updateTerminals(tasks = [], { context, connected = true } = {}) {
    for (const entry of [...entries]) if (entry.kind === 'terminal' || entry.kind === 'activity' || entry.kind === 'file' && entry.context) {
      if (entry.context !== context) { remove(entry.id); continue; }
      if (entry.command || entry.kind !== 'terminal') continue;
      const task = tasks.find(task => terminalKey(task, context) === entry.key || !entry.started && task.id === entry.taskID);
      if (task && !entry.started) { entry.started = terminalStart(task); entry.key = terminalKey(task, context); }
      renderTerminal(entry, task, connected);
    }
  }
  root.addEventListener('keydown', event => { if (event.key === 'Escape') { event.stopPropagation(); remove(selected); } });
  window.addEventListener('blur', endDrag);
  function editorState() {
    const entry = selectedTab();
    return entry && { title: entry.title, kind: entry.kind, width: 100 - Math.round(chatWidth),
      tabs: entries.map(item => item.title), mode: entry.toggleMarkdown ? (entry.markdownPreview ? 'preview' : 'source') : undefined,
      page: entry.pageCount ? entry.page : undefined, sheet: entry.sheets?.[entry.page - 1] };
  }
  function selectNamedTab(name) {
    const needle = name.toLowerCase();
    const matches = entries.filter(entry => entry.title.toLowerCase() === needle || entry.location?.toLowerCase() === needle);
    if (matches.length !== 1) throw new Error(matches.length ? 'More than one tab has that name. Choose an exact path.' : 'That tab is not open.');
    select(matches[0].id);
    return matches[0].title;
  }
  async function selectFilePage(number, sheet) {
    const entry = selectedTab();
    if (!entry) throw new Error('Open a file in the editor first.');
    if (sheet !== undefined) {
      const sheets = entry.sheets || [];
      const named = sheets.findIndex(item => item.toLowerCase() === sheet.toLowerCase());
      number = named >= 0 ? named + 1 : /^\d+$/.test(sheet) ? Number(sheet) : 0;
      if (number < 1 || number > sheets.length) throw new Error('Choose a sheet in the current workbook.');
    } else if (!entry.pageCount || number < 1 || number > entry.pageCount) {
      throw new Error('Choose a page in the current PDF.');
    }
    entry.page = number;
    if (!await load(entry)) throw new Error('The selected page could not be loaded.');
    return sheet !== undefined ? 'Showing sheet ' + entry.sheets[number - 1] + '.' : 'Showing PDF page ' + number + '.';
  }
  return {element:root, open, openFile, openEdits, openTerminal, openActivity, updateTerminals, closeFiles, close,
    editorState, selectNamedTab, selectFilePage,
    focusEditor: () => selectedTab()?.button.focus({preventScroll:true}),
    closeTab: () => remove(selected),
    reloadTab: async () => {
      const entry = selectedTab();
      return entry?.kind === 'file' && Boolean(await load(entry));
    },
    setEditorMode(mode) {
      const entry = selectedTab();
      if (!entry?.toggleMarkdown || entry.playingEdit) throw new Error('Open a Markdown preview before changing the editor view.');
      entry.toggleMarkdown(mode === 'preview');
    },
    setEditorWidth(percent) {
      if (!entries.length) throw new Error('Open a preview before changing its width.');
      if (!Number.isInteger(percent) || percent < 30 || percent > 70) throw new Error('Choose an editor width between 30% and 70%.');
      setChatWidth(100 - percent);
    },
  };
}
