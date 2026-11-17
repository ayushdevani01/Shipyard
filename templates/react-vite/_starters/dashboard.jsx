import { useState } from "react";

const orders = [
  { id: "FR-1104", destination: "Bristol", status: "Packed", value: 158 },
  { id: "FR-1105", destination: "Bath", status: "Incoming", value: 82 },
  { id: "FR-1106", destination: "Cardiff", status: "Dispatched", value: 214 },
  { id: "FR-1107", destination: "Exeter", status: "Incoming", value: 112 },
];

export default function App() {
  const [status, setStatus] = useState("All");
  const visible = orders.filter((order) => status === "All" || order.status === status);
  const currency = new Intl.NumberFormat("en-GB", { style: "currency", currency: "GBP" });
  return <main className="dashboard-starter"><header><strong>Freightline / Operations</strong><span>Sample data</span></header>
    <section><h1>Dispatch overview</h1><p>Track the status of your outbound orders.</p></section>
    <section className="metrics" aria-label="Order summary"><div><small>Orders</small><b>{orders.length}</b></div><div><small>Awaiting packing</small><b>{orders.filter((o) => o.status === "Incoming").length}</b></div><div><small>Total value</small><b>{currency.format(orders.reduce((total, o) => total + o.value, 0))}</b></div></section>
    <section className="orders"><label>Status <select value={status} onChange={(e) => setStatus(e.target.value)}>{["All", "Incoming", "Packed", "Dispatched"].map((value) => <option key={value}>{value}</option>)}</select></label><div className="table-scroll"><table><caption className="visually-hidden">Outbound orders</caption><thead><tr><th>Order</th><th>Destination</th><th>Status</th><th>Value</th></tr></thead><tbody>{visible.map((o) => <tr key={o.id}><th scope="row">{o.id}</th><td>{o.destination}</td><td>{o.status}</td><td>{currency.format(o.value)}</td></tr>)}</tbody></table></div></section>
  </main>;
}
