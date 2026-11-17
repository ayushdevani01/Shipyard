import { useState } from "react";

const views = {
  Incoming: ["Review supplier quote", "Prepare dispatch labels", "Confirm collection window"],
  Packed: ["Order FR-1042", "Order FR-1048"],
  Dispatched: ["Order FR-1037", "Order FR-1040", "Order FR-1041"],
};

export default function App() {
  const [view, setView] = useState("Incoming");
  return <main className="landing">
    <header><strong>Freightline</strong><a href="#workflow">Explore the workflow ↘</a></header>
    <div className="landing-body">
      <section><p className="eyebrow">Dispatch planning for independent shops</p><h1>Know what’s going out next.</h1><p>See what needs packing, what’s ready for pickup, and what already left the shop.</p><a className="action" href="#workflow">Try the sample workflow</a></section>
      <section id="workflow" className="workflow"><h2>Dispatch board</h2><p>Sample activity</p><div className="pill-row" aria-label="Shipment stage">{Object.keys(views).map((label) => <button key={label} type="button" aria-pressed={view === label} onClick={() => setView(label)}>{label}</button>)}</div><ul>{views[view].map((item) => <li key={item}>{item}</li>)}</ul></section>
    </div>
  </main>;
}
