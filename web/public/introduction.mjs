// Your details are asked in the chat, one question at a time. The first empty
// chat starts by itself; Settings starts it again to look over or change them.
export function introduction({ request, failed }) {
  const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  let context, work = Promise.resolve();
  const first = async () => { if (!(await request({ action: 'intro_status', timezone })).status) await request({ action: 'intro_start', timezone }); };
  return {
    observe(next) { if (next === context) return; context = next; work = work.then(() => next === context && first()).catch(failed); },
    open() { return work.then(() => request({ action: 'intro_open', timezone })); },
  };
}
