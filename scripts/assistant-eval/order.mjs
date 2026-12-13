// Use the first case in each family for live trials. Alternate the order
// within pairs without changing the input, budget or repetition number.
export function* liveTrials(cases, builds, { split, withoutGoal }) {
  const representatives = cases.filter((c, i) => cases.findIndex(other => c.family === other.family) === i);
  const reserved = split === 'held-out';
  let pair = 0;
  for (const budget of reserved && !withoutGoal ? [12, 3] : [12]) {
    for (let attempt = 1; attempt <= (reserved ? 3 : 1); attempt++) {
      for (const { family, id } of representatives) {
        const label = [family, budget, attempt].join('-');
        const order = pair++ % 2 ? builds.toReversed() : builds;
        for (const [index, build] of order.entries()) {
          yield { build, id, label, budget, position: builds.length > 1 ? index + 1 : undefined };
        }
      }
    }
  }
}
