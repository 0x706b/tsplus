import type {
    Box,
    Evidence,
} from "./model.js";

/** @@ fluent Box add */
export function add(self: Box, n: number): Box {
    return { value: self.value + n };
}

/** @@ operator Box + */
export function plus(self: Box, other: Box): Box {
    return { value: self.value + other.value };
}

/** @@ implicit */
export const defaultEvidence: Evidence<string> = { label: "implicit-ok" };
