// Ordinary play samples one outcome. The planner supplies a discrete draw
// visitor that explores the same choices and their conditional weights.
export const indexOfDraw = (random, size) => random.index ? random.index(size) : Math.floor(random() * size);
export const chance = (random, p) => random.chance ? random.chance(p) : random() < p;
