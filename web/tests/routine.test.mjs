// "Do this regularly…": the schedule a choice describes and the request sent.
import assert from 'node:assert/strict';
import test from 'node:test';
import { routineChoice, routineCron, routineLabel, routineRequest } from '../public/routine.mjs';

test('each choice becomes an exact cron line and a plain label', () => {
  const cases = [
    [{ every: 'day', time: '07:30' }, '30 7 * * *', 'every day at 07:30'],
    [{ every: 'weekday', time: '09:00' }, '0 9 * * 1-5', 'every weekday at 09:00'],
    [{ every: 'week', day: 1, time: '09:00' }, '0 9 * * 1', 'every Monday at 09:00'],
    [{ every: 'week', day: '0', time: '18:45' }, '45 18 * * 0', 'every Sunday at 18:45'],
    [{ every: 'month', date: 1, time: '08:05' }, '5 8 1 * *', 'on the 1st of every month at 08:05'],
    [{ every: 'month', date: 22, time: '23:59' }, '59 23 22 * *', 'on the 22nd of every month at 23:59'],
    [{ every: 'month', date: 13, time: '00:00' }, '0 0 13 * *', 'on the 13th of every month at 00:00'],
  ];
  for (const [choice, cron, label] of cases) {
    assert.equal(routineCron(choice), cron, JSON.stringify(choice));
    assert.equal(routineLabel(choice), label);
  }
});

test('odd input is made safe or refused', () => {
  assert.deepEqual(routineChoice({ every: 'hourly', day: 9, date: 31, time: '09:00' }), { every: 'week', day: 1, date: 1, time: '09:00' });
  for (const time of ['9:00', '24:00', '12:60', '', 'noon']) assert.throws(() => routineChoice({ time }), /Choose a time/);
});

test('the request quotes what was asked and names the schedule exactly', () => {
  const text = routineRequest('Summarise my unread newsletters\nand list the three worth reading', { every: 'week', day: 1, time: '09:00' }, 'Asia/Singapore');
  assert.equal(text, 'Make this a routine: every Monday at 09:00 (Asia/Singapore; cron "0 9 * * 1"), do again what I asked here:\n\n' +
    '> Summarise my unread newsletters\n> and list the three worth reading\n\nPropose it as a scheduled check for me to review.');
  assert.match(routineRequest('x', { every: 'day' }, 'not a zone; rm -rf'), /\(UTC; cron "0 9 \* \* \*"\)/);
  assert.match(routineRequest('x', { every: 'day' }, 'America/Argentina/Buenos_Aires'), /America\/Argentina\/Buenos_Aires/);
  assert.throws(() => routineRequest('   ', { every: 'day' }, 'UTC'), /no request/);
  assert.equal(/> (y+)/.exec(routineRequest('y'.repeat(5000), { every: 'day' }, 'UTC'))[1].length, 4000, 'long requests are cut');
});
