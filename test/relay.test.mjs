// Phones that find no direct way to each other talk through the server's relay.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { addKid, answer, hears, live, pair, ring, setUp, start } from './family.mjs';

const way = page => page.evaluate(async () => {
  const all = [...(await window.lastCall.getStats()).values()], t = all.find(s => s.type === 'transport');
  const c = all.find(s => s.id === all.find(s => s.id === t.selectedCandidatePairId).localCandidateId);
  return `${c.candidateType} ${c.relayProtocol}`;
});

for (const [name, tls, only, want] of [['over UDP', false, 'udp', 'relay udp'], ['over the website’s own https port', true, 'tls', 'relay tls']]) {
  test(`a relayed call ${name}`, async () => {
    const v = await start({ tls });
    try {
      const dad = await setUp(v, 'Dad', 'Harbor Street', { only });
      await addKid(dad, 'Juniper');
      const juniper = await pair(v, dad, 'Juniper', { only });
      await ring(juniper, 'Dad');
      await answer(dad);
      await Promise.all([live(juniper), live(dad)]);
      assert.equal(await way(juniper), want);
      for (const p of [juniper, dad]) {
        const h = await hears(p);
        assert.ok(h.packets > 100 && h.energy > 0, `${p.who}: ${JSON.stringify(h)}`);
      }
      assert.deepEqual(v.problems, []);
    } catch (e) { console.error(v.log(), v.problems); throw e; } finally { await v.stop(); }
  });
}
