import { Routes, Route } from "react-router-dom";
import Navbar from "./components/Navbar";
import Footer from "./components/Footer";
import Home from "./pages/Home";
import UserManual from "./pages/UserManual";
import DeployGuide from "./pages/DeployGuide";
import ArchitectureDoc from "./pages/ArchitectureDoc";
import DevGuide from "./pages/DevGuide";
import FAQ from "./pages/FAQ";
import Compare from "./pages/Compare";

export default function App() {
  return (
    <div className="min-h-screen">
      <Navbar />
      <main>
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/docs/manual" element={<UserManual />} />
          <Route path="/docs/deploy" element={<DeployGuide />} />
          <Route path="/docs/architecture" element={<ArchitectureDoc />} />
          <Route path="/docs/develop" element={<DevGuide />} />
          <Route path="/docs/faq" element={<FAQ />} />
          <Route path="/compare" element={<Compare />} />
          <Route path="*" element={<Home />} />
        </Routes>
      </main>
      <Footer />
    </div>
  );
}
