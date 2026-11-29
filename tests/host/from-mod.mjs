// A mod runs in its own VM realm, so its arrays, objects, Maps and Errors carry that realm's prototypes:
// assert.deepEqual against a value written here fails although the contents match, and `instanceof Error`
// is false. fromMod copies a value the mod returned (or handed to a fake) into this realm with
// structuredClone; compare arrays, Maps and Errors from a mod through it. A value holding a function can't
// be copied and throws; a class instance comes back as a plain object. Compare those field by field.
export function fromMod(value) {
  try { return structuredClone(value); }
  catch (e) { throw new Error(`fromMod can't copy the mod's value into this realm (${e.message}); compare its fields one by one`); }
}
