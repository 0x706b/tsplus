import {
    expect,
    test,
} from "vitest";
import { runFixture } from "../src/consumer.js";

test("fixture matches expected tsplus runtime values", () => {
    expect(runFixture()).toEqual({
        fluent: 5,
        operator: 7,
        macro: 12,
        evidence: "implicit-ok",
    });
});
