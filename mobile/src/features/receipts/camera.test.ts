import assert from 'node:assert/strict';
import { test } from 'node:test';

import { IOS_PHOTO_PRESET, isFocusTap, longEdge, pickPictureSize, PHOTO_QUALITY } from './camera.ts';

test('photo quality is high enough for small receipt digits', () => {
  assert.ok(PHOTO_QUALITY >= 0.9 && PHOTO_QUALITY <= 1);
});

test('longEdge reads WxH sizes, not presets', () => {
  assert.equal(longEdge('4000x3000'), 4000);
  assert.equal(longEdge('1080x1920'), 1920);
  assert.equal(longEdge('Photo'), null);
});

test('pickPictureSize: the largest size with a long edge of 2000–3000 px', () => {
  assert.equal(pickPictureSize(['640x480', '1920x1080', '2592x1944', '2048x1536', '4000x3000']), '2592x1944');
});

test('pickPictureSize: above 3000 only when nothing fits (the server scales it down)', () => {
  assert.equal(pickPictureSize(['1280x720', '1920x1080', '4608x3456', '4000x3000']), '4000x3000');
});

test('pickPictureSize: the largest when every size is small', () => {
  assert.equal(pickPictureSize(['640x480', '1600x1200']), '1600x1200');
});

test('pickPictureSize: iOS full resolution preset, no sizes → camera default', () => {
  assert.equal(pickPictureSize(['High', 'Photo', '1920x1080']), IOS_PHOTO_PRESET);
  assert.equal(pickPictureSize([]), undefined);
  assert.equal(pickPictureSize(undefined), undefined);
  assert.equal(pickPictureSize(['High', 'Medium']), undefined);
});

test('a pinch lift is not a focus tap', () => {
  assert.equal(isFocusTap(100), false);
  assert.equal(isFocusTap(2000), true);
});
