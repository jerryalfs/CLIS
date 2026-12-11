package worker

// maxItemsPerTick stops one busy tick from starving shutdown checks; leftovers wait one interval.
const maxItemsPerTick = 100
