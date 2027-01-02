import { runFixture } from "./consumer.js";

(globalThis as Record<string, unknown>).__NEOSCRIPT_RESULT__ = runFixture();
