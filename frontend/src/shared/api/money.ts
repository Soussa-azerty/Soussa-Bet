/** The API sends and takes money as integer millimes (fields ending in `Millimes`); screens work in TND. Convert only here. */
export const fromMillimes = (millimes: number) => millimes / 1000

export const toMillimes = (tnd: number) => Math.round(tnd * 1000)
