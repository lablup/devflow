import { expect, test } from 'vitest';

import { total } from './total';

test('adds the prices', () => {
  expect(total([1, 2, 3])).toBe(6);
});

test('is zero without prices', () => {
  expect(total([])).toBe(0);
});
