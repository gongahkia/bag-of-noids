// Setting up an API provider: choose one, enter the model and options,
// review where requests go, then enter the key. The key field is cleared as
// soon as it is sent and never kept on the page.
import { element } from './text.mjs';
import { brandIcon, setBrandIcon, providerBrand, providerLabel } from './brands.mjs';

function button(label, action, className = "quiet") {
  const node = element("button", label, className);
  node.type = "button";
  node.addEventListener("click", action);
  return node;
}

export function providerSetup({ call, execute, openDetail, closeDetail, detailTitle }) {
  async function show(provider, model, context) {
    const { rows } = await call({ op: "providers", action: "status", context });
    if (provider) {
      const row = rows?.find(item => item.id === provider);
      if (!row) throw Error('This provider is no longer available. Refresh Models and try again.');
      editProvider({...row, model: model || row.model}, context); return;
    }
    const select = element("select"), label = element("label", "API provider");
    for (const row of rows || []) {
      const item = element("option", providerLabel(row.id) + ' · ' + row.id);
      item.value = row.id; select.append(item);
    }
    const mark = brandIcon(providerBrand(select.value));
    select.addEventListener("change", () => setBrandIcon(mark, providerBrand(select.value)));
    const field = element("div", undefined, "brand-select"); field.append(mark, select); label.append(field);
    openDetail("Provider setup", label, button("Continue", () => {
      const row = rows?.find(item => item.id === select.value);
      if (row) editProvider(row, context);
    }));
}

  function labeledInput(label, value = "", type = "text") {
  const wrapper = element("label", label), field = element("input");
  field.type = type;
  field.value = value;
  wrapper.append(field);
  return { wrapper, field };
}
  function editProvider(row, context) {
  const model = labeledInput("Model", row.model || "");
  const endpoint = labeledInput("Endpoint override");
  endpoint.field.placeholder = "Keep current endpoint";
  const replace = labeledInput("Enter a new API key after review", "", "checkbox");
  replace.field.checked = !row.stored && !row.ambient;
  const options = new Map((row.fields || []).map(name => [name, labeledInput(name.replaceAll("_", " "), row.options?.[name] || (name === "api_version" ? row.api_version : ""))]));
  const extra = element("details");
  extra.append(element("summary", "Endpoint and provider options"), endpoint.wrapper, ...[...options.values()].map(item => item.wrapper));
  openDetail(providerLabel(row.id), model.wrapper, extra, replace.wrapper, button("Review settings", () => void execute(async () => {
    const { review } = await call({
      op: "providers", action: "review", provider: row.id, replaceKey: replace.field.checked, context,
      input: {
        model: model.field.value, endpoint_mode: endpoint.field.value ? "override" : "retain", endpoint: endpoint.field.value,
        api_version: options.get("api_version")?.field.value || "",
        options: Object.fromEntries([...options].filter(([name]) => name !== "api_version").map(([name, item]) => [name, item.field.value])),
      },
    });
    if (!review) throw new Error("The provider review is unavailable.");
    const key = labeledInput("API key", "", "password");
    key.field.autocomplete = "off";
    const needsKey = replace.field.checked;
    openDetail("Review provider setup",
      element("p", review.provider + " · " + review.model), element("p", "Processing destination · " + review.destination),
      element("p", "Credential · " + review.credential_action),
      ...Object.entries(review.options || {}).map(([name, value]) => element("p", name.replaceAll("_", " ") + " · " + value)),
      ...(needsKey ? [key.wrapper] : []),
      button("Save and select", () => void execute(async () => {
        const secret = key.field.value;
        key.field.value = "";
        const saved = await call({ op: "providers", action: "save", provider: row.id, reviewId: review.id, key: secret, context });
        if (!saved.confirmed) throw new Error("Provider setup was not confirmed. Review the current settings.");
        closeDetail();
      }), "send"));
    detailTitle().prepend(brandIcon(providerBrand(review.provider)));
  }), "send"));
  detailTitle().prepend(brandIcon(providerBrand(row.id)));
}
  return { show };
}
