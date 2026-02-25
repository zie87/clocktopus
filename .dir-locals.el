((go-mode . (
   ;; Start LSP on C++ files
   (eval . (eglot-ensure))

   ;; Configure dape to talk to gdbserver
   (eval . (setq-local dape-debug-program
				   '("dlv" "dap" "--listen=:38697" "--log")))
   (eval . (message "Loaded Go Guix env: %s" default-directory))
  ))
 (nil . (
   (eval . (when (getenv "GUIX_ENVIRONMENT")
			  ;; add Guix’s Emacs site-lisp to load-path
			  (let ((dir (expand-file-name
						  "share/emacs/site-lisp"
						  (getenv "GUIX_ENVIRONMENT"))))
				(when (file-directory-p dir)
				  (add-to-list 'load-path dir)
				  (normal-top-level-add-subdirs-to-load-path))))))))
