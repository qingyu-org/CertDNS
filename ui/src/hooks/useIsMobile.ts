import { useSyncExternalStore } from "react";

const MOBILE_MEDIA_QUERY = "(max-width: 767.98px)";

const subscribe = (onStoreChange: () => void) => {
  const mql = window.matchMedia(MOBILE_MEDIA_QUERY);
  mql.addEventListener("change", onStoreChange);
  return () => mql.removeEventListener("change", onStoreChange);
};

const getSnapshot = () => window.matchMedia(MOBILE_MEDIA_QUERY).matches;

const useIsMobile = () => useSyncExternalStore(subscribe, getSnapshot, () => false);

export default useIsMobile;
