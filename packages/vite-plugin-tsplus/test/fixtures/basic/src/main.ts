import { runFixture } from "./consumer.js";

(globalThis as Record<string, unknown>).__TSPLUS_RESULT__ = runFixture();
