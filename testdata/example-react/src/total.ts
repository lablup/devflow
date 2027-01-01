export function total(prices: number[]): number {
  return prices.reduce((sum, price) => price + sum, 0);
}
