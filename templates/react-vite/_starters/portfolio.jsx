const cases = [
  { title: "Reading room", area: "Cultural / Editorial", summary: "An identity and publishing system for a neighborhood library." },
  { title: "Field notes", area: "Digital / Product", summary: "A quieter interface for collecting observations on the move." },
  { title: "Common ground", area: "Brand / Wayfinding", summary: "A visual language for a shared community garden." },
];

export default function App() {
  return <main className="portfolio">
    <header><strong>Studio Vale</strong><a href="#about">About the studio</a></header>
    <section className="portfolio-intro"><p className="eyebrow">Sample portfolio</p><h1>Design for places people share.</h1><p>Selected identities, interfaces, and publishing projects.</p></section>
    <section aria-label="Selected work">{cases.map((item) => <details key={item.title}><summary><span>{item.title}</span><small>{item.area}</small></summary><p>{item.summary}</p></details>)}</section>
    <section id="about"><h2>About the studio</h2><p>Studio Vale is an independent practice working across design, publishing, and digital products.</p></section>
  </main>;
}
