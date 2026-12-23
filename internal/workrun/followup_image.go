package workrun

// FollowupImageGuidance asks a scheduled check to name one picture for its
// follow-up card when a well-known company or product is what the check is
// about (a stock, a vendor, an app). Noids takes the line out of the result
// (inbox.TakeImage); the local web server fetches and checks an https
// picture itself, so the page never loads it from elsewhere.
const FollowupImageGuidance = `If this check is about one well-known company, product or place and a small picture would help the person recognise it at a glance, add one line on its own: Image: <reference>. Use brand:<id> for a logo Noids ships (for example brand:nvidia, brand:openai, brand:github); otherwise give the https address of a small PNG, JPEG, GIF or WebP logo or picture (at most 512 KB, no SVG) from the company's own site or another reputable public source you found while checking. Never invent an address, never use a tracking or signed link, and leave the line out when nothing fits. The line is not shown as text.`
