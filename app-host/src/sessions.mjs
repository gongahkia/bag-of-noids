import { EventEmitter } from "node:events";
import { randomUUID } from 'node:crypto';

// A process owns a chat's execution. Changing the visible chat never moves its
// operation, approval token, queue or event stream into a different process.
export class Sessions extends EventEmitter {
  current;
  switching = false;
  issue = "";
  workers = new Set();
  #spawn;
  #seen = new WeakMap();
  #previous = new WeakMap();
  #unread = new Map();
  #transition = Promise.resolve();
  #stopping = false;
  #retiring = new WeakSet();
  #reconnecting = new WeakSet();
  #recovering = new WeakSet();
  #busyTimer;
  #busyTries = 0;
  #recoveryScheduled = false;
  #resumeStarting;
	#dialogueSeen = new WeakMap();
	#dialogueConfig = new WeakMap();
	#dialogueScheduled = false;
  #idleSince = new WeakMap();
  #sweeper;
  // A background chat with nothing running or waiting closes its process
  // after this long; opening the chat again starts a new one.
  static idleAfter = 5 * 60_000;
  // Closing the app signals its chat processes too. Waiting a moment tells a
  // chat that crashed from one that closed with the app.
  static reopenAfter = 300;
  // A chat still held by a closing copy of the app is looked at again, first
  // after this long and then less and less often.
  static busyAfter = 2000;
  constructor(spawn) {
    super(); this.#spawn = spawn;
    this.#sweeper = setInterval(() => this.sweepIdle(), 60_000);
    this.#sweeper.unref?.();
  }
  #isIdle(worker) {
    const state = worker.state;
    return worker.closed || !state?.running && !state?.dialogue_busy && !state?.queued && !state?.external && !state?.pending_connection &&
      !state?.pending_approval && !state?.receipt_busy && !state?.catalog_busy && !state?.goal_busy;
  }
  // Closes background chats idle for idleAfter. Returns how many it closed.
  sweepIdle(now = Date.now()) {
    // A chat switched away from may send no further update; start its clock here.
    for (const worker of this.workers) if (worker !== this.current && this.#isIdle(worker) && !this.#idleSince.has(worker)) this.#idleSince.set(worker, now);
    const stale = [...this.workers].filter(worker => worker !== this.current && this.#isIdle(worker) &&
      this.#idleSince.has(worker) && now - this.#idleSince.get(worker) >= Sessions.idleAfter);
    if (!stale.length || this.#stopping) return Promise.resolve(0);
    const operation = this.#transition.then(async () => {
      let closed = 0;
      for (const worker of stale) {
        if (worker === this.current || !this.workers.has(worker) || !this.#isIdle(worker)) continue;
        this.#retiring.add(worker); await worker.stop(); this.workers.delete(worker); closed++;
      }
      if (closed) this.emit("change");
      return closed;
    });
    this.#transition = operation.catch(() => {});
    return operation;
  }
  get busy() { return [...this.workers].some(worker => !worker.closed && (worker.state?.running || worker.state?.dialogue_busy || (worker.state?.receipt_busy || worker.state?.catalog_busy || worker.state?.goal_busy) || worker.state?.pending_connection || worker.state?.pending_approval || worker.state?.external)); }
  get pending() { return [...this.workers].some(worker => !worker.closed && worker.state?.queued); }
  get reconnecting() { return !!this.current && this.#reconnecting.has(this.current); }
  #runningCount() {
    return [...this.workers].filter(worker => !worker.closed && (worker.state?.running || worker === this.#resumeStarting)).length;
  }
  settled() { return this.#transition; }
  activity() {
    const rows = new Map(this.#unread);
    for (const update of this.current?.state?.update_conversations ?? []) {
      rows.set(update.id, { id: update.id, title: update.title, status: update.count === 1 ? "New update" : `${update.count} updates`, running: false });
    }
    for (const worker of this.workers) {
      if (this.#retiring.has(worker)) continue;
      const state = worker.state;
      if (!state?.conversation_id) continue;
      const queued = state.queue?.some(item => item.auto_resume) && !this.#recovering.has(worker) ? "Waiting to resume" : "Paused";
      const status = this.#reconnecting.has(worker) ? "Reconnecting" : worker.closed ? "Disconnected" : state.pending_approval ? "Needs review" : state.running ? state.cancelling ? "Stopping" : "Working" : state.queued ? queued : rows.get(state.conversation_id)?.status;
      if (status) rows.set(state.conversation_id, { id: state.conversation_id, title: state.title, status, running: !!state.running });
    }
    return [...rows.values()];
  }
  // Direct renderer navigation is limited to projected activity or the exact
  // ancestry supplied by the current native owner. An idle/retired parent is
  // still a valid ancestry link, but arbitrary conversation IDs are not.
  canOpen(id) {
    if (typeof id !== "string" || !/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,95}$/.test(id)) return false;
    const primary = this.current?.state?.primary_conversation_id;
    const openTask = !!primary && [...this.workers].some(worker => !worker.closed && worker.state?.conversation_id === id && worker.state?.dialogue_task?.parent_id === primary);
    return !!(this.activity().some(item => item.id === id) || !this.current?.closed && (openTask || this.current?.state?.branch?.conversation_id === id || this.current?.state?.dialogue_task?.parent_id === id || this.current?.state?.dialogue?.some(turn => turn.task_chat === id)));
  }
  #changed(worker) {
    const before = this.#previous.get(worker), state = worker.state;
    if (before?.running && !state?.running && !worker.closed) this.#recovering.delete(worker);
    if (worker.closed && state?.running && !state.cancelling && state.conversation_id &&
        !this.#stopping && this.workers.has(worker) && !this.#retiring.has(worker) && !this.#recovering.has(worker)) {
      this.#reopenInterrupted(worker);
    }
    const changedPreferences = before?.preferences_revision !== undefined && state?.preferences_revision !== undefined && before.preferences_revision !== state.preferences_revision;
    if (changedPreferences || before?.terminal_preferences?.id && state?.terminal_preferences?.initialized && !state.terminal_preferences.issue && before.terminal_preferences.id !== state.terminal_preferences.id) {
      for (const other of this.workers) if (other !== worker && !other.closed && other.refreshPreferences) {
        void other.refreshPreferences().catch(error => { this.issue = "Saved preferences changed, but a cached chat could not refresh: " + error.message; this.emit("change"); });
      }
    }
    if (before?.running && !state?.running && state?.conversation_id && worker !== this.current) {
      const completion = [...(state.messages ?? [])].reverse().find(message => message.activity)?.activity?.state;
      this.#unread.set(state.conversation_id, { id: state.conversation_id, title: state.title, status: completion === "failed" ? "Needs attention" : completion === "stopped" ? "Stopped" : "Finished", running: false });
    }
    if (this.#unread.size > 64) this.#unread.delete(this.#unread.keys().next().value);
    this.#previous.set(worker, state);
    if (worker === this.current || !this.#isIdle(worker)) this.#idleSince.delete(worker);
    else if (!this.#idleSince.has(worker)) this.#idleSince.set(worker, Date.now());
	const dispatch = state?.dialogue_dispatch;
	if (!this.#stopping && !worker.closed && dispatch && this.#dialogueSeen.get(worker) !== dispatch.sequence) {
		this.#dialogueSeen.set(worker, dispatch.sequence);
		const operation = this.#transition.then(() => this.#dispatchDialogue(worker, dispatch));
		this.#transition = operation.catch(error => { this.issue = error.message; this.emit("change"); });
	}
	this.#scheduleDialogue();
    this.#scheduleRecovery();
    if (state && !state.requests_busy && worker === this.current) this.#busyTries = 0;
    this.#retryBusy();
    const request = state?.session_request;
    if (!this.#stopping && worker === this.current && request && this.#seen.get(worker) !== request.sequence) {
      this.#seen.set(worker, request.sequence);
      void this.open(request).catch(error => { this.issue = error.message; this.emit("change"); });
    }
    this.emit("change");
  }
  #reopenInterrupted(worker) {
    if (this.#reconnecting.has(worker)) return;
    this.#reconnecting.add(worker);
    const operation = this.#transition.then(async () => {
      if (worker.closed) await new Promise(done => setTimeout(done, Sessions.reopenAfter));
      if (this.#stopping || this.#retiring.has(worker)) return;
      const id = worker.state.conversation_id;
      if ([...this.workers].some(other => other !== worker && !other.closed && other.state?.conversation_id === id)) {
        this.workers.delete(worker);
        return;
      }
      this.workers.delete(worker);
      let replacement;
      try {
        replacement = await this.#create({ conversation_id: id });
        if (this.current === worker) {
          await replacement.focus(true);
          this.current = replacement;
        }
        if (!worker.closed) { this.#retiring.add(worker); await worker.stop(); }
      } catch (error) {
        if (replacement) {
          this.#retiring.add(replacement);
          await replacement.stop();
          this.workers.delete(replacement);
        }
        this.workers.add(worker);
        throw error;
      }
    }).finally(() => {
      this.#reconnecting.delete(worker);
      this.#scheduleRecovery();
      this.emit("change");
    });
    this.#transition = operation.catch(error => { this.issue = error.message; this.emit("change"); });
  }
  // Another copy of the app held this chat when it opened, usually one that is
  // still closing. Open it again so its task can continue.
  #retryBusy() {
    const busy = () => [...this.workers].find(worker => !worker.closed && !this.#retiring.has(worker) && worker.state?.requests_busy && !worker.state.running && !worker.state.panel);
    if (this.#stopping || this.#busyTimer || !busy()) return;
    this.#busyTimer = setTimeout(() => {
      this.#busyTimer = undefined;
      const worker = busy();
      if (worker && !this.#stopping) this.#reopenInterrupted(worker);
    }, Math.min(60_000, Sessions.busyAfter * 2 ** this.#busyTries++));
    this.#busyTimer.unref?.();
  }
  #scheduleRecovery() {
    if (this.#recoveryScheduled || this.#stopping || this.#runningCount() >= 3) return;
    const worker = [...this.workers].find(owner => this.#recoverableRequest(owner));
    if (!worker) return;
    this.#recoveryScheduled = true;
    const operation = this.#transition.then(async () => {
      const item = this.#recoverableRequest(worker);
      if (this.#stopping || !item || this.#runningCount() >= 3) return;
      // The original native admission validates the checkpoint again before
      // inference. An unconfirmed handoff is never retried within this owner.
      this.#recovering.add(worker);
      this.#resumeStarting = worker;
      this.#scheduleDialogue();
      const result = await worker.controlRun({ request_id: randomUUID(), id: item.id, action: "resume" });
      if (result.error) throw new Error(result.error);
    }).finally(() => {
      this.#recoveryScheduled = false;
      this.#resumeStarting = undefined;
      this.#scheduleDialogue();
      this.#scheduleRecovery();
      this.emit("change");
    });
    this.#transition = operation.catch(error => { this.issue = error.message; this.emit("change"); });
  }
  #recoverableRequest(worker) {
    const state = worker.state;
    if (worker.closed || this.#retiring.has(worker) || this.#recovering.has(worker) ||
        !state || state.running || state.panel || state.external || state.pending_connection ||
        state.pending_approval || state.requests_issue) return;
    return state.queue?.find(item => item.auto_resume);
  }
	#scheduleDialogue() {
		if (this.#dialogueScheduled || this.#stopping) return;
		this.#dialogueScheduled = true;
		queueMicrotask(() => {
			this.#dialogueScheduled = false;
			if (this.#stopping) return;
			const live = [...this.workers].filter(worker => !worker.closed && !this.#retiring.has(worker));
			for (const worker of live) {
				if (!worker.configureDialogue) continue;
				const host = {
					can_start: this.#runningCount() < 3,
					other_busy: live.some(owner => owner !== worker && owner.state?.running),
					peers: live.filter(owner => !!worker.state?.conversation_id && !!owner.state?.dialogue_task && owner.state.dialogue_task.parent_id === worker.state.conversation_id).map(owner => {
						const { parent_id, ...peer } = owner.state.dialogue_task; return peer;
					}),
				};
				const signature = JSON.stringify(host);
				if (this.#dialogueConfig.get(worker) === signature) continue;
				this.#dialogueConfig.set(worker, signature); worker.configureDialogue(host);
			}
		});
	}
	async #dispatchDialogue(parent, request) {
		if (this.#stopping || parent.closed || parent.state?.dialogue_dispatch?.sequence !== request.sequence) return;
		const result = { turn_id: request.turn_id, child_id: request.child_id };
		try {
			if (request.kind === "task") {
				if (this.#runningCount() >= 3) throw new Error("Three tasks are working. Wait for one to finish or stop the selected task.");
				let owner = [...this.workers].find(worker => !worker.closed && worker.state?.conversation_id === request.child_id);
				// Creation is background-only: no focus, current-chat or active-chat change.
				owner ??= await this.#create({ conversation_id: request.child_id });
				await owner.bootstrapDialogue(parent.state.conversation_id, request.turn_id);
			} else if (request.kind === "guide" || request.kind === "stop" || request.kind === "revise_plan" || request.kind === "revise_action" || request.kind === "approve") {
				const owner = [...this.workers].find(worker => !worker.closed && worker.state?.conversation_id === request.child_id);
				if (request.kind === "revise_plan" && !owner?.state?.running && this.#runningCount() >= 3) throw new Error("Three tasks are working. Wait for one to finish before revising this plan.");
				if (request.kind === "approve" && !owner?.state?.running && this.#runningCount() >= 3) throw new Error("Three tasks are working. Wait for one to finish before starting this plan.");
				const localRevision = (request.kind === "revise_plan" || request.kind === "revise_action") && owner === parent && typeof request.owner_task === "string";
				const origin = localRevision ? { parent_id: parent.state.conversation_id, turn_id: request.owner_task } : owner?.state?.dialogue_task;
				if (!origin || origin.parent_id !== parent.state.conversation_id) throw new Error("The original task owner is unavailable; inspect it before sending another control.");
				const receipt = await owner.controlDialogue({ parent_id: origin.parent_id, turn_id: origin.turn_id, request_id: request.turn_id, run_id: request.target_run, action: request.kind, instruction: request.instruction || "" });
				if (receipt?.cancelled_plan === true && request.kind === "stop") result.cancelled_plan = true;
				if (receipt?.revising_plan === true && request.kind === "revise_plan") result.revising_plan = true;
			} else throw new Error("Unknown conversation task request.");
		} catch (error) { result.error = error.message; }
		// Never repeat an unconfirmed bootstrap/control. The original owner retains
		// its admission and exact external-action receipts for explicit inspection.
		if (!parent.closed) await parent.finishDialogue(result);
	}
  async #create(request) {
    if (this.workers.size >= 4) {
      const idle = [...this.workers].find(worker => worker !== this.current && this.#isIdle(worker));
      if (!idle) throw new Error("Four chats are open. Finish a task or review a paused queue before opening another.");
      this.#retiring.add(idle); await idle.stop(); this.workers.delete(idle);
    }
    const worker = this.#spawn(request);
    this.workers.add(worker);
    worker.on("state", () => this.#changed(worker));
    worker.on("closed", () => this.#changed(worker));
    try { await worker.ready(); this.#scheduleRecovery(); return worker; }
    catch (error) { await worker.stop(); this.workers.delete(worker); throw error; }
  }
  open(request = {}) {
    const operation = this.#transition.then(async () => {
      if (this.#stopping) throw new Error("Bag of Noids is closing.");
      this.switching = true; this.issue = ""; this.emit("change");
      const previous = this.current;
      let next, created = false;
      try {
        if (previous && !previous.closed) await previous.focus(false);
        next = [...this.workers].find(worker => !worker.closed && request.conversation_id && (request.goal ? worker.state?.goal_id === request.conversation_id : worker.state?.conversation_id === request.conversation_id));
        if (request.view === "/connections") next ??= [...this.workers].find(worker => !worker.closed && worker.state?.pending_connection);
        if (!next) { next = await this.#create(request); created = true; }
        if (request.catalog_version) {
          const result = await next.catalog({ action: 'verify', request_id: randomUUID(), id: request.conversation_id, version: request.catalog_version });
          if (result.error) throw new Error(result.error);
        }
        await next.focus(true);
        this.current = next;
        this.#unread.delete(next.state?.conversation_id);
        if (request.view) await next.apply({ type: "navigate", text: request.view });
        else if (next.state?.panel) await next.apply({ type: "navigate", text: "/chat" });
      } catch (error) {
        if (created && next && next !== previous) {
          this.#retiring.add(next); await next.stop(); this.workers.delete(next);
        } else if (next && next !== previous && !next.closed) await next.focus(false).catch(() => {});
        if (previous && !previous.closed) await previous.focus(true).catch(() => {});
        this.current = previous; this.issue = error.message;
        throw error;
      } finally { this.switching = false; this.emit("change"); }
    });
    this.#transition = operation.catch(() => {});
    return operation;
  }
  restoreBackground(ids) {
    const operation = this.#transition.then(async () => {
      for (const id of ids) {
        if (this.#stopping || this.workers.size >= 4) break;
        if ([...this.workers].some(worker => worker.state?.conversation_id === id)) continue;
        try {
          await this.#create({ conversation_id: id });
        } catch (error) {
          this.issue = error.message;
          this.emit("change");
        }
      }
    });
    this.#transition = operation.catch(error => { this.issue = error.message; this.emit("change"); });
  }
  assertSend(frame) {
    if (this.switching || this.#stopping) throw new Error("Wait for this conversation to open.");
    if (!this.current || this.current.closed) throw new Error("Reconnect to this chat before sending.");
    const profileAction = /^\/(data|recovery)(\s|$)/.test(frame.text ?? "") || ["/data", "/recovery"].includes(this.current.state?.destination);
    if (profileAction && (this.current.state?.receipt_busy || this.current.state?.catalog_busy || this.current.state?.goal_busy)) throw new Error("Wait for the current local operation before changing retained data or recovery settings.");
    const otherBusy = [...this.workers].some(worker => worker !== this.current && !worker.closed && (worker.state?.running || worker.state?.queued || (worker.state?.receipt_busy || worker.state?.catalog_busy || worker.state?.goal_busy) || worker.state?.pending_connection || worker.state?.pending_approval || worker.state?.external));
    if (otherBusy && (/^\/(data|recovery)(\s|$)/.test(frame.text ?? "") || ["/data", "/recovery"].includes(this.current.state?.destination))) throw new Error("Finish work in the other chats before changing retained data or recovery settings.");
    const starting = frame.type === "upload_submit" || frame.type === "queue" && ["run", "resume"].includes(frame.queue?.action) || frame.type === "submit" && !frame.text?.startsWith("/") || frame.type === "task_plan" && ["approve", "start"].includes(frame.task_plan?.action);
    if (starting && !(frame.type === "upload_submit" && this.current.state?.dialogue_active) && !this.current.state?.running && this.#runningCount() >= 3) throw new Error("Three chats are working. Wait for one to finish, or stop it before sending this message.");
  }
  async resumeConnection(frame) {
    if (frame.type !== "navigate" || frame.text !== "/connections") return false;
    const owner = [...this.workers].find(worker => !worker.closed && worker.state?.pending_connection);
    if (!owner || owner === this.current) return false;
    await this.open({ view: "/connections" }); return true;
  }
  async prepareProfileAction(frame) {
    if (!/^\/(data|recovery)(\s|$)/.test(frame.text ?? "") && !["/data", "/recovery"].includes(this.current?.state?.destination)) return;
    this.assertSend(frame);
    // An intentional profile reset must not leave a cached private transcript
    // in another idle process. Running/queued sessions were rejected above.
    for (const worker of this.workers) if (worker !== this.current) {
      this.#retiring.add(worker); await worker.stop(); this.workers.delete(worker);
    }
    this.#unread.clear(); this.emit("change");
  }
  async restart() {
    await this.#transition;
    const current = this.current, id = current?.state?.conversation_id;
    if (current && !current.closed && (current.state?.running || (current.state?.receipt_busy || current.state?.catalog_busy || current.state?.goal_busy) || current.state?.external || current.state?.pending_connection)) throw new Error("Finish this chat's current operation before reconnecting.");
    if (current) { this.#retiring.add(current); await current.stop(); this.workers.delete(current); }
    return this.open(id ? { conversation_id: id } : {});
  }
  async prepareUpdate() {
    await this.#transition;
    if (this.busy || this.pending) throw new Error("Finish work and queued messages in all chats before restarting.");
    for (const worker of this.workers) if (!worker.closed) {
      this.#retiring.add(worker);
      try { await worker.prepareUpdate(); } catch (error) { this.#retiring.delete(worker); throw error; }
    }
  }
  // Called before anything else shuts down, so no chat is reopened meanwhile.
  closing() { this.#stopping = true; clearTimeout(this.#busyTimer); }
  async stop() {
    this.closing();
    clearInterval(this.#sweeper);
    await this.#transition;
    await Promise.all([...this.workers].map(worker => worker.stop()));
  }
}
