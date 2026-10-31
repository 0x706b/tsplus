# ts-plus documentation guide

This directory organizes the TypeScript-Go port documentation by purpose:

- [`implementation/`](implementation/) contains step-by-step implementation records. [Step 0](implementation/step-0/implementation.md) establishes the compatibility and test foundation; [step 1](implementation/step-1/implementation.md) defines immutable metadata, checker-local results, transactional publication, and independent emit/service preparation. Annotation extraction and language behavior remain subsequent steps.
- [`source-inventory.md`](source-inventory.md) tracks source files, diagnostics, feature obligations, and their planned step ownership.
- The [ts-plus design specification](../../../tsplus/docs/tsplus/README.md) and its chapters describe the source compiler's behavior; this is the reference for compatibility, not a record of Go implementation status.
- The [port plan](../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) defines the planned implementation sequence and compatibility decisions.
