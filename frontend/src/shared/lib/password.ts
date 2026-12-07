const first = ['Bulldog', 'Kennel', 'Pack', 'Sahel', 'Medina', 'Carthage', 'Jasmine', 'Harbour']
const last = ['Kef', 'Ari', 'Rue', 'Sfax', 'Gab', 'Nab', 'Tun', 'Soc']
const pick = (list: string[]) => list[crypto.getRandomValues(new Uint32Array(1))[0]! % list.length]!

/** A starting password staff can read out at the counter, like the designs' "Bulldog-7392-Kef". */
export const makePassword = () => `${pick(first)}-${String(1000 + (crypto.getRandomValues(new Uint32Array(1))[0]! % 9000))}-${pick(last)}`
