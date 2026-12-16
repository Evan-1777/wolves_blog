if (["/__demo/settings", "/__demo/editor"].includes(location.pathname)) {
  void import("./studio");
} else {
  void import("../public/demo");
}
