export const maxSteps = 100;
export const maxInstructionLength = 20_000;

export const instructionLength = (steps: readonly string[]) =>
  steps.reduce((length, step) => length + Array.from(step).length, 0);
