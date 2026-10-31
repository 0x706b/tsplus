/** @tsplus tailRec */
function f(n: number): number {
    const x = n;
    if (n === 0) return x;
    return f(n - 1);
}
export const result = f(3);
