export const maxSteps = 100;
export const maxInstructionLength = 20_000;

export const instructionLength = (steps: readonly string[]) =>
  steps.reduce((length, step) => length + Array.from(step).length, 0);

export const splitInstructions = (text: string) =>
  text.split(/(?:\r?\n|\r(?!\n))(?:[^\S\r\n]*(?:\r?\n|\r(?!\n)))+/).filter((step) => step.trim());
