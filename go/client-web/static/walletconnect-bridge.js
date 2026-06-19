/**
 * Loads @walletconnect/ethereum-provider via jsDelivr UMD (no bundler / esm.sh).
 * QR pairing uses qrcodejs when showQrModal is disabled on the provider.
 */
(function (global) {
  'use strict';

  var WC_PROVIDER_URL =
    'https://cdn.jsdelivr.net/npm/@walletconnect/ethereum-provider@2.21.1/dist/index.umd.js';
  var QR_LIB_URL = 'https://cdn.jsdelivr.net/npm/qrcodejs@1.0.0/qrcode.min.js';

  function loadScript(src) {
    return new Promise(function (resolve, reject) {
      var sel = 'script[data-src="' + src.replace(/"/g, '') + '"]';
      var existing = document.querySelector(sel);
      if (existing) {
        if (existing.getAttribute('data-loaded') === '1') {
          resolve();
          return;
        }
        existing.addEventListener('load', function () { resolve(); });
        existing.addEventListener('error', function () {
          reject(new Error('Failed to load script: ' + src));
        });
        return;
      }
      var s = document.createElement('script');
      s.src = src;
      s.async = true;
      s.setAttribute('data-src', src);
      s.onload = function () {
        s.setAttribute('data-loaded', '1');
        resolve();
      };
      s.onerror = function () {
        reject(new Error('Failed to load script: ' + src));
      };
      document.head.appendChild(s);
    });
  }

  var providerClassPromise = null;

  function getEthereumProviderClass() {
    if (!providerClassPromise) {
      providerClassPromise = loadScript(WC_PROVIDER_URL).then(function () {
        var pkg = global['@walletconnect/ethereum-provider'];
        if (!pkg || !pkg.EthereumProvider) {
          throw new Error('WalletConnect UMD loaded but EthereumProvider is missing');
        }
        return pkg.EthereumProvider;
      });
    }
    return providerClassPromise;
  }

  function ensureQrLib() {
    if (typeof global.QRCode !== 'undefined') {
      return Promise.resolve();
    }
    return loadScript(QR_LIB_URL);
  }

  global.WalletConnectBridge = {
    getEthereumProviderClass: getEthereumProviderClass,
    ensureQrLib: ensureQrLib,
  };
})(typeof window !== 'undefined' ? window : globalThis);
