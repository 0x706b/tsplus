import {
    type Box,
    identity,
    need,
} from "./model.js";

export interface FixtureResult {
    readonly fluent: number;
    readonly operator: number;
    readonly macro: number;
    readonly evidence: string;
}

export function runFixture(): FixtureResult {
    const a: Box = { value: 2 };
    const b: Box = { value: 5 };
    const fluent = a.add(3).value;
    const operator = (a + b).value;
    const macro = identity(fluent + operator);
    const evidence = need();
    return { fluent, operator, macro, evidence };
}
