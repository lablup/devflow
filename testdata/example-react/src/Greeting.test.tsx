import { renderToStaticMarkup } from 'react-dom/server';
import { expect, test } from 'vitest';

import { Greeting } from './Greeting';

test('greets by name', () => {
  expect(renderToStaticMarkup(<Greeting name="Ada" />)).toBe('<p>Hello, Ada!</p>');
});
