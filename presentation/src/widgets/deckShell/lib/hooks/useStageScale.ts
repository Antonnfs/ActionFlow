import { useEffect, useState } from 'react';

const stage = { width: 1600, height: 900 };

const getScale = () => Math.min(window.innerWidth / stage.width, window.innerHeight / stage.height);

/** Fits the fixed 1600 × 900 stage into the window, so every projector shows the same layout. */
export const useStageScale = () => {
  const [scale, setScale] = useState(getScale);

  useEffect(() => {
    const update = () => setScale(getScale());
    window.addEventListener('resize', update);
    return () => window.removeEventListener('resize', update);
  }, []);

  return scale;
};
