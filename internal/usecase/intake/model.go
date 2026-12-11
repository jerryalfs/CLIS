package intake

// maxChangesPerDelivery bounds one delivery; HubSpot sends at most 100 events per webhook batch.
const maxChangesPerDelivery = 100
